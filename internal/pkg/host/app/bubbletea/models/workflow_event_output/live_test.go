package workflow_event_output

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/suite"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/infra/repository"
)

func TestLiveWorkflowEventOutputTestSuite(t *testing.T) {
	suite.Run(t, new(LiveWorkflowEventOutputTestSuite))
}

// countingLogReader counts how many times a file is opened.
type countingLogReader struct {
	*repository.AppendFileStore
	reads int
}

func (t *countingLogReader) NewReader(filePath string) (io.ReadCloser, error) {
	t.reads++

	return t.AppendFileStore.NewReader(filePath)
}

type LiveWorkflowEventOutputTestSuite struct {
	suite.Suite

	auditLogsPath string
	activeModel   *layout.ActiveModel
	logReader     *countingLogReader
	model         tea.Model
}

func (t *LiveWorkflowEventOutputTestSuite) SetupTest() {
	t.auditLogsPath = t.T().TempDir()
	t.Require().NoError(os.MkdirAll(filepath.Join(t.auditLogsPath, executionEventName, workflowName), 0700))

	t.activeModel = layout.NewActiveModel()
	t.activeModel.SetActiveModel("workflow_event_tree")
	t.logReader = &countingLogReader{AppendFileStore: repository.NewAppendFileStore()}
	t.model = NewModel(
		t.activeModel,
		t.auditLogsPath,
		repository.NewJSONFileRepository[domain.ContainerStepMap](),
		repository.NewJSONFileRepository[*domain.WorkflowStepLogMeta](),
		t.logReader,
		WithLive(),
	)

	t.send(messages.ComponentSizeMsg{Width: 100, Height: 30})
}

func (t *LiveWorkflowEventOutputTestSuite) send(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	t.model, cmd = t.model.Update(msg)

	return cmd
}

// choose selects a container, returning the command that reads its recorded
// output, if there is one.
func (t *LiveWorkflowEventOutputTestSuite) choose(containerName string) tea.Cmd {
	return t.send(messages.WorkflowEventSelected{
		ExecutionEventName: executionEventName,
		WorkflowName:       workflowName,
		ContainerName:      containerName,
	})
}

func (t *LiveWorkflowEventOutputTestSuite) chooseAndLoad(containerName string) {
	cmd := t.choose(containerName)
	t.Require().NotNil(cmd)
	t.send(cmd())
}

func (t *LiveWorkflowEventOutputTestSuite) step(containerName string, stepID string, exitCode *uint8) {
	t.send(messages.WorkflowStepUpdated{
		WorkflowName:     workflowName,
		ContainerName:    containerName,
		StepID:           stepID,
		Command:          "run-" + stepID,
		Arguments:        []string{"with space"},
		WorkingDirectory: "/app",
		ExitCode:         exitCode,
	})
}

func (t *LiveWorkflowEventOutputTestSuite) output(containerName string, stepID string, offset int, output string) {
	t.send(messages.WorkflowStepOutput{
		WorkflowName:  workflowName,
		ContainerName: containerName,
		StepID:        stepID,
		Offset:        int64(offset),
		Output:        output,
	})
}

func (t *LiveWorkflowEventOutputTestSuite) record(stepID string, output string) {
	t.Require().NoError(os.WriteFile(t.recordedPath(stepID), []byte(output), 0600))
}

func (t *LiveWorkflowEventOutputTestSuite) recordedPath(stepID string) string {
	return filepath.Join(t.auditLogsPath, executionEventName, workflowName, stepID+".out")
}

// lines returns the lines shown below the heading, without surrounding space.
func (t *LiveWorkflowEventOutputTestSuite) lines() []string {
	var lines []string

	for _, line := range strings.Split(ansi.Strip(t.model.View().Content), "\n")[1:] {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}

	return lines
}

func exitCode(code uint8) *uint8 {
	return &code
}

func (t *LiveWorkflowEventOutputTestSuite) TestStepsAreShownInOrder() {
	t.choose("php-1")

	t.step("php-1", "A", nil)
	t.Equal([]string{`* $ run-A "with space" (path: /app, running)`}, t.lines())

	t.output("php-1", "A", 0, "first\n")
	t.step("php-1", "A", exitCode(0))
	t.step("php-1", "B", nil)
	t.step("php-1", "B", exitCode(2))

	t.Equal([]string{
		`* $ run-A "with space" (path: /app, exit: 0)`,
		"first",
		`* $ run-B "with space" (path: /app, exit: 2)`,
		"(no output)",
	}, t.lines())
}

func (t *LiveWorkflowEventOutputTestSuite) TestOutputIsAppendedAsItArrives() {
	t.choose("php-1")
	t.step("php-1", "A", nil)

	t.output("php-1", "A", 0, "one\ntw")
	t.Equal([]string{"one", "tw"}, t.lines()[1:])

	t.output("php-1", "A", 6, "o\r")
	t.output("php-1", "A", 8, "\nthree")
	t.Equal([]string{"one", "two", "three"}, t.lines()[1:])

	t.Zero(t.logReader.reads)
}

func (t *LiveWorkflowEventOutputTestSuite) TestOutputSplitWithinCharacter() {
	t.choose("php-1")
	t.step("php-1", "A", nil)

	text := "naïve ✓"
	t.output("php-1", "A", 0, text[:3])
	t.output("php-1", "A", 3, text[3:])

	t.Equal([]string{text}, t.lines()[1:])
}

func (t *LiveWorkflowEventOutputTestSuite) TestMatchesRecordedRendering() {
	recorded := "\r\n\r\n  indented\r\n\r\nprogress 1\rprogress 2\r\n   \nlast  \n \n\n"

	t.choose("php-1")
	t.step("php-1", "A", nil)
	for i := range len(recorded) {
		t.output("php-1", "A", i, recorded[i:i+1])
	}
	t.step("php-1", "A", exitCode(0))

	// The same run, as shown by wflogs
	workflowPath := filepath.Join(t.auditLogsPath, executionEventName, workflowName)
	t.record("A", recorded)
	stepMaps := repository.NewJSONFileRepository[domain.ContainerStepMap]()
	t.Require().NoError(stepMaps.Save(filepath.Join(workflowPath, containerStepMapFile), domain.ContainerStepMap{"php-1": {"A"}}))
	metas := repository.NewJSONFileRepository[*domain.WorkflowStepLogMeta]()
	t.Require().NoError(metas.Save(filepath.Join(workflowPath, "A"+stepMetaFileSuffix), &domain.WorkflowStepLogMeta{
		Command: "run-A", Arguments: []string{"with space"}, WorkingDirectory: "/app",
	}))

	var wflogs tea.Model = NewModel(t.activeModel, t.auditLogsPath, stepMaps, metas, t.logReader)
	wflogs, _ = wflogs.Update(messages.ComponentSizeMsg{Width: 100, Height: 30})
	wflogs, cmd := wflogs.Update(messages.WorkflowEventSelected{
		ExecutionEventName: executionEventName, WorkflowName: workflowName, ContainerName: "php-1",
	})
	wflogs, _ = wflogs.Update(cmd())

	t.Equal(wflogs.View().Content, t.model.View().Content)
}

func (t *LiveWorkflowEventOutputTestSuite) TestOutputForOtherEntriesIsIgnored() {
	t.choose("php-1")
	t.step("php-1", "A", nil)
	t.step("web-1", "B", nil)
	t.output("web-1", "B", 0, "not shown\n")
	t.send(messages.WorkflowStepOutput{WorkflowName: "pre_start_container", ContainerName: "php-1", StepID: "C", Output: "nor this\n"})

	t.Len(t.lines(), 1)
}

func (t *LiveWorkflowEventOutputTestSuite) TestEntryWithoutSteps() {
	t.Nil(t.choose("php-1"))

	t.Equal([]string{"No steps were executed for this container"}, t.lines())
}

func (t *LiveWorkflowEventOutputTestSuite) TestEntryWithoutOutputReadsNothing() {
	t.step("php-1", "A", nil)

	t.Nil(t.choose("php-1"))
	t.Zero(t.logReader.reads)
	t.Len(t.lines(), 1)
}

func (t *LiveWorkflowEventOutputTestSuite) TestSelectionChangeReadsRecordedOutput() {
	t.choose("php-1")
	t.step("php-1", "A", nil)
	t.output("php-1", "A", 0, "from php\n")
	t.step("web-1", "B", nil)
	t.output("web-1", "B", 0, "from web\n")
	t.record("A", "from php\n")
	t.record("B", "from web\n")

	t.chooseAndLoad("web-1")
	t.Equal([]string{"from web"}, t.lines()[1:])
	t.Equal(1, t.logReader.reads)

	t.output("web-1", "B", 9, "more\n")
	t.Equal([]string{"from web", "more"}, t.lines()[1:])

	// Nothing was kept for the first entry, so it is read again
	t.output("php-1", "A", 9, "later\n")
	t.record("A", "from php\nlater\n")

	t.chooseAndLoad("php-1")
	t.Equal([]string{"from php", "later"}, t.lines()[1:])
	t.Equal(2, t.logReader.reads)
}

func (t *LiveWorkflowEventOutputTestSuite) TestRecordedOutputAheadOfMessages() {
	t.step("php-1", "A", nil)
	t.output("php-1", "A", 0, "one\n")
	t.record("A", "one\ntwo\nthr")

	t.chooseAndLoad("php-1")
	t.output("php-1", "A", 4, "two\n")
	t.output("php-1", "A", 8, "three\nfour\n")

	t.Equal([]string{"one", "two", "three", "four"}, t.lines()[1:])
}

func (t *LiveWorkflowEventOutputTestSuite) TestRecordedOutputBehindMessages() {
	t.step("php-1", "A", nil)
	t.output("php-1", "A", 0, "one\n")
	t.output("php-1", "A", 4, "two\n")
	t.record("A", "one\n")

	cmd := t.choose("php-1")
	t.Require().NotNil(cmd)

	recorded := make(chan struct{})
	go func() {
		defer close(recorded)

		time.Sleep(100 * time.Millisecond)
		_ = t.logReader.Append(t.recordedPath("A"), []byte("two\n"))
	}()

	t.send(cmd())
	<-recorded

	t.output("php-1", "A", 8, "three\n")
	t.Equal([]string{"one", "two", "three"}, t.lines()[1:])
}

func (t *LiveWorkflowEventOutputTestSuite) TestOutputArrivingDuringReadIsKept() {
	t.step("php-1", "A", nil)
	t.output("php-1", "A", 0, "one\n")
	t.record("A", "one\ntwo\n")

	cmd := t.choose("php-1")
	t.output("php-1", "A", 4, "two\n")
	t.output("php-1", "A", 8, "three\n")
	t.send(cmd())

	t.Equal([]string{"one", "two", "three"}, t.lines()[1:])
}

func (t *LiveWorkflowEventOutputTestSuite) TestSupersededReadIsIgnored() {
	t.step("php-1", "A", nil)
	t.output("php-1", "A", 0, "one\n")
	t.step("web-1", "B", nil)
	t.record("A", "one\n")

	superseded := t.choose("php-1")
	stale := superseded()
	t.choose("web-1")

	t.output("php-1", "A", 4, "two\n")
	t.record("A", "one\ntwo\n")
	current := t.choose("php-1")

	t.send(stale)
	t.Contains(ansi.Strip(t.model.View().Content), "Loading")

	t.send(current())
	t.Equal([]string{"one", "two"}, t.lines()[1:])
}

func (t *LiveWorkflowEventOutputTestSuite) TestRecordedOutputDeleted() {
	t.step("php-1", "A", nil)
	t.output("php-1", "A", 0, "one\n")
	t.step("php-1", "A", exitCode(0))

	t.chooseAndLoad("php-1")

	t.Equal([]string{
		`* $ run-A "with space" (path: /app, exit: 0)`,
		"(recorded output is no longer available)",
	}, t.lines())
}

func (t *LiveWorkflowEventOutputTestSuite) TestSelectedOutputSurvivesDeletion() {
	t.choose("php-1")
	t.step("php-1", "A", nil)
	t.output("php-1", "A", 0, "one\n")
	t.Require().NoError(os.RemoveAll(t.auditLogsPath))
	t.output("php-1", "A", 4, "two\n")

	t.Equal([]string{"one", "two"}, t.lines()[1:])
}

func (t *LiveWorkflowEventOutputTestSuite) outputLines(stepID string, from int, to int) {
	for i := from; i <= to; i++ {
		t.output("php-1", stepID, (i-1)*9, fmt.Sprintf("line %03d\n", i))
	}
}

func (t *LiveWorkflowEventOutputTestSuite) assertShows(shown string, hidden string) {
	view := ansi.Strip(t.model.View().Content)

	t.Contains(view, shown)
	t.NotContains(view, hidden)
}

func (t *LiveWorkflowEventOutputTestSuite) TestFollowsTheEnd() {
	t.choose("php-1")
	t.step("php-1", "A", nil)

	t.outputLines("A", 1, 50)
	t.assertShows("line 050", "line 001")

	t.outputLines("A", 51, 100)
	t.assertShows("line 100", "line 050")

	t.send(messages.ComponentSizeMsg{Width: 100, Height: 10})
	t.assertShows("line 100", "line 090")
}

func (t *LiveWorkflowEventOutputTestSuite) TestKeepsPositionOnceScrolled() {
	t.choose("php-1")
	t.step("php-1", "A", nil)
	t.outputLines("A", 1, 50)
	t.send(messages.WorkflowEventOutputFocused{})
	t.send(tea.KeyPressMsg{Code: tea.KeyPgUp})
	t.assertShows("line 022", "line 050")
	before := t.lines()

	t.outputLines("A", 51, 100)
	t.step("web-1", "B", nil)
	t.output("web-1", "B", 0, "elsewhere\n")
	t.Equal(before, t.lines())

	// The step's own heading gains its exit code
	t.step("php-1", "A", exitCode(0))
	t.Equal(before[1:], t.lines()[1:])
}

func (t *LiveWorkflowEventOutputTestSuite) TestKeyThatDoesNotScrollKeepsFollowing() {
	t.choose("php-1")
	t.step("php-1", "A", nil)
	t.outputLines("A", 1, 50)
	t.send(messages.WorkflowEventOutputFocused{})
	t.send(tea.KeyPressMsg{Code: tea.KeyDown})

	t.outputLines("A", 51, 60)
	t.assertShows("line 060", "line 001")
}

func (t *LiveWorkflowEventOutputTestSuite) TestFollowsAgainForNewSelection() {
	t.choose("php-1")
	t.step("php-1", "A", nil)
	t.outputLines("A", 1, 50)
	t.send(messages.WorkflowEventOutputFocused{})
	t.send(tea.KeyPressMsg{Code: tea.KeyHome})
	t.assertShows("line 001", "line 050")

	var recorded strings.Builder
	for i := 1; i <= 50; i++ {
		_, _ = fmt.Fprintf(&recorded, "line %03d\n", i)
	}
	t.record("A", recorded.String())

	t.choose("web-1")
	t.chooseAndLoad("php-1")
	t.assertShows("line 050", "line 001")
}
