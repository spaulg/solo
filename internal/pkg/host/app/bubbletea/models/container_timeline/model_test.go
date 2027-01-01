package container_timeline

import (
	"errors"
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

const executionEventName = "2026-12-27T09-00-00.1Z"
const headerLines = 1

func TestContainerTimelineModelTestSuite(t *testing.T) {
	suite.Run(t, new(ContainerTimelineModelTestSuite))
}

type ContainerTimelineModelTestSuite struct {
	suite.Suite

	auditLogsPath string
	activeModel   *layout.ActiveModel
}

// failingLogReader cannot read any output.
type failingLogReader struct{}

func (t failingLogReader) NewReader(_ string) (io.ReadCloser, error) {
	return nil, errors.New("mock read error")
}

func (t *ContainerTimelineModelTestSuite) SetupTest() {
	t.auditLogsPath = t.T().TempDir()
	t.activeModel = layout.NewActiveModel()
	t.activeModel.SetActiveModel("container_list")
}

func (t *ContainerTimelineModelTestSuite) writeOutput(workflowName string, stepID string, output string) {
	workflowPath := filepath.Join(t.auditLogsPath, executionEventName, workflowName)
	t.Require().NoError(os.MkdirAll(workflowPath, 0700))
	t.Require().NoError(os.WriteFile(filepath.Join(workflowPath, stepID+".out"), []byte(output), 0600))
}

func (t *ContainerTimelineModelTestSuite) numberedLines(prefix string, count int) []string {
	lines := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		lines = append(lines, fmt.Sprintf("%s line %04d", prefix, i))
	}

	return lines
}

// newWorkflow returns a workflow that ran one step for each step ID.
func (t *ContainerTimelineModelTestSuite) newWorkflow(
	name string,
	status domain.WorkflowStatus,
	stepIDs ...string,
) domain.WorkflowTimeline {
	workflow := domain.WorkflowTimeline{Name: name, Status: status, Offset: time.Second}
	for _, stepID := range stepIDs {
		workflow.Steps = append(workflow.Steps, domain.StepTimeline{
			ID:       stepID,
			Command:  "run-" + stepID,
			Offset:   time.Second,
			Finished: true,
			Duration: time.Second,
		})
	}

	return workflow
}

func (t *ContainerTimelineModelTestSuite) newModel(width int, height int) tea.Model {
	var model tea.Model = NewModel(t.activeModel, t.auditLogsPath, repository.NewAppendFileStore())
	model, _ = model.Update(messages.ComponentSizeMsg{Width: width, Height: height})

	return model
}

func (t *ContainerTimelineModelTestSuite) newContainerSelected(
	name string,
	workflows ...domain.WorkflowTimeline,
) messages.ContainerSelected {
	return messages.ContainerSelected{
		ExecutionEventName: executionEventName,
		Container: &domain.ContainerTimeline{
			Name:      name,
			FullName:  "test_project-" + name,
			Workflows: workflows,
		},
	}
}

// selectContainer selects a container and loads the output of its steps.
func (t *ContainerTimelineModelTestSuite) selectContainer(
	model tea.Model,
	name string,
	workflows ...domain.WorkflowTimeline,
) tea.Model {
	model, cmd := model.Update(t.newContainerSelected(name, workflows...))
	t.Require().NotNil(cmd)
	model, _ = model.Update(cmd())

	return model
}

func (t *ContainerTimelineModelTestSuite) content(model tea.Model) string {
	return ansi.Strip(model.View().Content)
}

// timelineLines returns the lines shown below the header, without trailing spaces.
func (t *ContainerTimelineModelTestSuite) timelineLines(model tea.Model) []string {
	lines := strings.Split(t.content(model), "\n")
	t.Require().GreaterOrEqual(len(lines), headerLines)
	lines = lines[headerLines:]

	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}

	return lines
}

// shownLines returns the lines of the timeline without the space below them.
func (t *ContainerTimelineModelTestSuite) shownLines(model tea.Model) []string {
	return strings.Split(strings.TrimRight(strings.Join(t.timelineLines(model), "\n"), "\n"), "\n")
}

// heading returns the heading of a workflow, with single spaces.
func (t *ContainerTimelineModelTestSuite) heading(model tea.Model, workflowName string) string {
	for _, line := range t.timelineLines(model) {
		fields := strings.Fields(line)
		if len(fields) > 2 && fields[2] == workflowName {
			return strings.Join(fields, " ")
		}
	}

	t.Failf("Heading not found", "%s", workflowName)

	return ""
}

func (t *ContainerTimelineModelTestSuite) TestView_BeforeSelection() {
	t.Contains(t.content(t.newModel(80, 20)), "Select a container to view its timeline")
}

func (t *ContainerTimelineModelTestSuite) TestView_ShowsStatusOfEachWorkflow() {
	timedOut := t.newWorkflow("post_execute_container", domain.WorkflowTimedOut)
	timedOut.Offset = 72300 * time.Millisecond

	skipped := t.newWorkflow("first_pre_execute_service", domain.WorkflowSkipped)
	skipped.Offset = 12300 * time.Millisecond

	model := t.selectContainer(
		t.newModel(120, 60),
		"php-1",
		t.newWorkflow("first_pre_execute_container", domain.WorkflowSucceeded, "a", "b", "c"),
		skipped,
		t.newWorkflow("pre_execute_container", domain.WorkflowFailed, "d"),
		timedOut,
		t.newWorkflow("post_execute_service", domain.WorkflowIncomplete, "e", "f"),
	)

	t.Contains(t.content(model), "php-1")
	t.Regexp(`^. ✓ first_pre_execute_container succeeded · 3 steps · \+1\.0s$`, t.heading(model, "first_pre_execute_container"))
	t.Regexp(`^. – first_pre_execute_service skipped · 0 steps · \+12\.3s$`, t.heading(model, "first_pre_execute_service"))
	t.Regexp(`^. ✗ pre_execute_container failed · 1 step · \+1\.0s$`, t.heading(model, "pre_execute_container"))
	t.Regexp(`^. ! post_execute_container timed out · 0 steps · \+1m12\.3s$`, t.heading(model, "post_execute_container"))
	t.Regexp(`^. … post_execute_service incomplete · 2 steps · \+1\.0s$`, t.heading(model, "post_execute_service"))
}

func (t *ContainerTimelineModelTestSuite) TestView_OffsetRoundsUpToOneMinute() {
	workflow := t.newWorkflow("pre_execute_container", domain.WorkflowFailed, "a")
	workflow.Offset = 59960 * time.Millisecond

	model := t.selectContainer(t.newModel(120, 20), "php-1", workflow)

	t.Contains(t.heading(model, "pre_execute_container"), "+1m0.0s")
}

func (t *ContainerTimelineModelTestSuite) TestView_ShowsStepsWithAllOutput() {
	first := t.numberedLines("first", 1000)
	second := t.numberedLines("second", 1000)
	t.writeOutput("pre_execute_container", "a", strings.Join(first, "\n")+"\n")
	t.writeOutput("pre_execute_container", "b", strings.Join(second, "\r\n")+"\r\n")

	workflow := domain.WorkflowTimeline{
		Name:   "pre_execute_container",
		Status: domain.WorkflowFailed,
		Offset: 12 * time.Second,
		Steps: []domain.StepTimeline{
			{
				ID:               "a",
				Name:             "Clear project cache",
				Command:          "rm",
				Arguments:        []string{"-rf", "var/my cache"},
				WorkingDirectory: "/var/www/project",
				Offset:           12300 * time.Millisecond,
				Finished:         true,
				Duration:         200 * time.Millisecond,
			},
			{
				ID:               "b",
				Command:          "make",
				WorkingDirectory: "/srv",
				Offset:           13 * time.Second,
				Finished:         true,
				ExitCode:         3,
				Duration:         72 * time.Second,
			},
		},
	}

	expected := []string{
		"    Clear project cache  +12.3s",
		`    $ rm -rf "var/my cache"  (path: /var/www/project, exit: 0, took 0.2s)`,
	}
	for _, line := range first {
		expected = append(expected, "      "+line)
	}

	expected = append(expected, "    $ make  +13.0s  (path: /srv, exit: 3, took 1m12.0s)")
	for _, line := range second {
		expected = append(expected, "      "+line)
	}

	model := t.selectContainer(t.newModel(120, 2100), "php-1", workflow)

	t.Equal(expected, t.shownLines(model)[1:])
}

func (t *ContainerTimelineModelTestSuite) TestView_KeepsBlankLinesInOutput() {
	t.writeOutput("pre_execute_container", "a", "\n  indented\n\nlast\n")

	model := t.selectContainer(
		t.newModel(120, 20), "php-1", t.newWorkflow("pre_execute_container", domain.WorkflowFailed, "a"),
	)

	t.Equal([]string{"", "        indented", "", "      last"}, t.shownLines(model)[2:])
}

func (t *ContainerTimelineModelTestSuite) TestView_StepWithoutOutput() {
	model := t.selectContainer(
		t.newModel(120, 20), "php-1", t.newWorkflow("pre_execute_container", domain.WorkflowFailed, "a"),
	)

	t.Equal([]string{
		"    $ run-a  +1.0s  (exit: 0, took 1.0s)",
		"      (no output)",
	}, t.shownLines(model)[1:])
}

func (t *ContainerTimelineModelTestSuite) TestView_UnfinishedStep() {
	t.writeOutput("pre_execute_container", "a", "partial output")

	workflow := t.newWorkflow("pre_execute_container", domain.WorkflowIncomplete)
	workflow.Steps = []domain.StepTimeline{
		{ID: "a", Command: "sleep", Arguments: []string{"60"}, WorkingDirectory: "/srv", Offset: 2 * time.Second},
	}

	model := t.selectContainer(t.newModel(120, 20), "php-1", workflow)

	t.Equal([]string{
		"    $ sleep 60  +2.0s  (path: /srv, not finished)",
		"      partial output",
	}, t.shownLines(model)[1:])
}

func (t *ContainerTimelineModelTestSuite) TestView_WorkflowWithoutSteps() {
	model := t.selectContainer(
		t.newModel(120, 20), "php-1", t.newWorkflow("pre_execute_container", domain.WorkflowTimedOut),
	)

	t.Equal([]string{"    (no steps ran)"}, t.shownLines(model)[1:])
}

func (t *ContainerTimelineModelTestSuite) TestView_OutputCannotBeRead() {
	var model tea.Model = NewModel(t.activeModel, t.auditLogsPath, failingLogReader{})
	model, _ = model.Update(messages.ComponentSizeMsg{Width: 120, Height: 20})
	model = t.selectContainer(model, "php-1", t.newWorkflow("pre_execute_container", domain.WorkflowFailed, "a"))

	t.Contains(t.content(model), "$ run-a")
	t.Contains(t.content(model), "mock read error")
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_DiscardsOutputOfAnotherContainer() {
	model := t.newModel(120, 20)
	_, staleCmd := model.Update(t.newContainerSelected(
		"php-1", t.newWorkflow("pre_execute_container", domain.WorkflowFailed, "stale"),
	))

	model = t.selectContainer(model, "php-2", t.newWorkflow("pre_execute_container", domain.WorkflowFailed, "a"))
	t.Require().NotNil(staleCmd)
	model, _ = model.Update(staleCmd())

	t.Contains(t.content(model), "$ run-a")
	t.NotContains(t.content(model), "$ run-stale")
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ClearsWhenCommandChanges() {
	model := t.selectContainer(
		t.newModel(120, 20), "php-1", t.newWorkflow("pre_execute_container", domain.WorkflowFailed, "a"),
	)
	t.Contains(t.content(model), "$ run-a")

	model, _ = model.Update(messages.ExecutionEventHighlighted{ExecutionEvent: "other"})
	t.NotContains(t.content(model), "$ run-a")
	t.Contains(t.content(model), "Select a container to view its timeline")
}

func (t *ContainerTimelineModelTestSuite) focus(model tea.Model) tea.Model {
	model, _ = model.Update(messages.TimelineFocused{})

	return model
}

func (t *ContainerTimelineModelTestSuite) press(model tea.Model, code rune) tea.Model {
	model, _ = model.Update(tea.KeyPressMsg{Code: code})

	return model
}

// newThreeWorkflowModel returns a focused model with three collapsed workflows.
func (t *ContainerTimelineModelTestSuite) newThreeWorkflowModel() tea.Model {
	return t.focus(t.selectContainer(
		t.newModel(120, 20),
		"php-1",
		t.newWorkflow("first", domain.WorkflowSucceeded, "a"),
		t.newWorkflow("second", domain.WorkflowSucceeded, "b"),
		t.newWorkflow("third", domain.WorkflowSucceeded, "c"),
	))
}

// expandedNames returns the names of the expanded workflows, checking that only those
// show their steps.
func (t *ContainerTimelineModelTestSuite) expandedNames(model tea.Model) []string {
	names := make([]string, 0)

	for _, workflow := range model.(Model).workflows {
		name := workflow.timeline.Name
		expanded := strings.HasPrefix(t.heading(model, name), "▾ ")
		if expanded {
			names = append(names, name)
		} else {
			t.True(strings.HasPrefix(t.heading(model, name), "▸ "))
		}

		for _, step := range workflow.timeline.Steps {
			t.Equal(expanded, strings.Contains(t.content(model), "$ run-"+step.ID))
		}
	}

	return names
}

// selectedName returns the name of the workflow whose heading is styled as selected.
func (t *ContainerTimelineModelTestSuite) selectedName(model tea.Model) string {
	names := make([]string, 0)

	for _, workflow := range model.(Model).workflows {
		if strings.Contains(model.View().Content, DefaultStyles().Selected.Render(workflow.timeline.Name)) {
			names = append(names, workflow.timeline.Name)
		}
	}

	t.Require().Len(names, 1)

	return names[0]
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ExpandsWorkflowsThatDidNotSucceed() {
	model := t.selectContainer(
		t.newModel(120, 40),
		"php-1",
		t.newWorkflow("succeeded", domain.WorkflowSucceeded, "a"),
		t.newWorkflow("failed", domain.WorkflowFailed, "b"),
		t.newWorkflow("skipped", domain.WorkflowSkipped),
		t.newWorkflow("timed_out", domain.WorkflowTimedOut, "c"),
		t.newWorkflow("incomplete", domain.WorkflowIncomplete, "d"),
	)

	t.Equal([]string{"failed", "timed_out", "incomplete"}, t.expandedNames(model))
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_SelectsWithArrowKeys() {
	model := t.newThreeWorkflowModel()
	t.Equal("first", t.selectedName(model))

	model = t.press(model, tea.KeyUp)
	t.Equal("first", t.selectedName(model))

	model = t.press(t.press(model, tea.KeyDown), tea.KeyDown)
	t.Equal("third", t.selectedName(model))

	model = t.press(model, tea.KeyDown)
	t.Equal("third", t.selectedName(model))

	model = t.press(model, tea.KeyUp)
	t.Equal("second", t.selectedName(model))
	t.Empty(t.expandedNames(model))
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_SelectsWithLetterKeys() {
	model := t.press(t.newThreeWorkflowModel(), 'j')
	t.Equal("second", t.selectedName(model))

	model = t.press(model, 'k')
	t.Equal("first", t.selectedName(model))
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_TogglesOnlySelectedWorkflow() {
	model := t.press(t.newThreeWorkflowModel(), tea.KeyDown)

	model = t.press(model, tea.KeyEnter)
	t.Equal([]string{"second"}, t.expandedNames(model))
	t.Equal("second", t.selectedName(model))

	model = t.press(model, tea.KeyEnter)
	t.Empty(t.expandedNames(model))
	t.Equal("second", t.selectedName(model))
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ResetsForAnotherContainer() {
	model := t.press(t.press(t.newThreeWorkflowModel(), tea.KeyDown), tea.KeyEnter)

	model = t.selectContainer(
		model,
		"php-2",
		t.newWorkflow("first", domain.WorkflowSucceeded, "d"),
		t.newWorkflow("second", domain.WorkflowSucceeded, "e"),
	)

	t.Equal("first", t.selectedName(model))
	t.Empty(t.expandedNames(model))
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_IgnoresKeysWithoutFocus() {
	model := t.newThreeWorkflowModel()
	t.activeModel.SetActiveModel("container_list")

	model = t.press(t.press(model, tea.KeyDown), tea.KeyEnter)

	t.Equal("first", t.selectedName(model))
	t.Empty(t.expandedNames(model))
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_DoesNotTakeFocusWithoutContainer() {
	t.focus(t.newModel(120, 20))

	t.True(t.activeModel.IsActive("container_list"))
}

// newLongModel returns a focused model with two expanded workflows of 32 lines each,
// and all the lines of its timeline. The pane shows 10 lines.
func (t *ContainerTimelineModelTestSuite) newLongModel() (tea.Model, []string) {
	t.writeOutput("first", "a", strings.Join(t.numberedLines("first", 30), "\n"))
	t.writeOutput("second", "b", strings.Join(t.numberedLines("second", 30), "\n"))

	workflows := []domain.WorkflowTimeline{
		t.newWorkflow("first", domain.WorkflowFailed, "a"),
		t.newWorkflow("second", domain.WorkflowFailed, "b"),
	}

	lines := t.shownLines(t.selectContainer(t.newModel(120, 100), "php-1", workflows...))
	t.Require().Len(lines, 64)

	return t.focus(t.selectContainer(t.newModel(120, 10+headerLines), "php-1", workflows...)), lines
}

// assertScrolls checks which line is at the top of the pane after a key is pressed, and
// that the selected workflow is unchanged.
func (t *ContainerTimelineModelTestSuite) assertScrolls(
	model tea.Model,
	lines []string,
	msg tea.KeyPressMsg,
	expectedOffset int,
) tea.Model {
	model, _ = model.Update(msg)

	t.Equal(lines[expectedOffset:expectedOffset+10], t.timelineLines(model), msg.String())
	t.Equal(0, model.(Model).selectedIndex)

	return model
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ScrollsByPage() {
	model, lines := t.newLongModel()

	model = t.assertScrolls(model, lines, tea.KeyPressMsg{Code: tea.KeyPgDown}, 10)
	model = t.assertScrolls(model, lines, tea.KeyPressMsg{Code: 'f'}, 20)
	model = t.assertScrolls(model, lines, tea.KeyPressMsg{Code: tea.KeySpace}, 30)
	model = t.assertScrolls(model, lines, tea.KeyPressMsg{Code: tea.KeyPgUp}, 20)
	t.assertScrolls(model, lines, tea.KeyPressMsg{Code: 'b'}, 10)
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ScrollsByHalfPage() {
	model, lines := t.newLongModel()

	model = t.assertScrolls(model, lines, tea.KeyPressMsg{Code: 'd'}, 5)
	model = t.assertScrolls(model, lines, tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}, 10)
	model = t.assertScrolls(model, lines, tea.KeyPressMsg{Code: 'u'}, 5)
	t.assertScrolls(model, lines, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}, 0)
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ScrollsToTopAndBottom() {
	model, lines := t.newLongModel()

	model = t.assertScrolls(model, lines, tea.KeyPressMsg{Code: tea.KeyEnd}, 54)
	model = t.assertScrolls(model, lines, tea.KeyPressMsg{Code: tea.KeyHome}, 0)
	model = t.assertScrolls(model, lines, tea.KeyPressMsg{Code: 'g', Mod: tea.ModShift, Text: "G"}, 54)
	t.assertScrolls(model, lines, tea.KeyPressMsg{Code: 'g'}, 0)
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ReachesEveryLine() {
	model, lines := t.newLongModel()

	reached := t.timelineLines(model)
	for range 6 {
		model = t.press(model, tea.KeyPgDown)
		reached = append(reached, t.timelineLines(model)...)
	}

	t.Subset(reached, lines)
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_SelectionShowsWorkflow() {
	model, lines := t.newLongModel()

	model = t.press(model, tea.KeyDown)
	t.Equal(lines[32:42], t.timelineLines(model))

	model = t.press(model, tea.KeyUp)
	t.Equal(lines[:10], t.timelineLines(model))
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ReturnsToSelectionWhenToggled() {
	model, _ := t.newLongModel()

	model = t.press(t.press(model, tea.KeyEnd), tea.KeyEnter)

	t.True(strings.HasPrefix(t.heading(model, "first"), "▸ "))
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_KeepsSelectedHeadingVisible() {
	workflows := make([]domain.WorkflowTimeline, 0)
	for i := 1; i <= 8; i++ {
		workflows = append(workflows, t.newWorkflow(fmt.Sprintf("workflow_%d", i), domain.WorkflowSucceeded, "a"))
	}

	model := t.focus(t.selectContainer(t.newModel(120, 3+headerLines), "php-1", workflows...))

	for i := 2; i <= 8; i++ {
		model = t.press(model, tea.KeyDown)
		t.Contains(t.content(model), fmt.Sprintf("workflow_%d", i))
	}

	model, _ = model.Update(messages.ComponentSizeMsg{Width: 120, Height: 1 + headerLines})
	t.Contains(t.content(model), "workflow_8")

	// Growing again leaves no unused space above the timeline
	model, _ = model.Update(messages.ComponentSizeMsg{Width: 120, Height: 20})
	t.Contains(t.content(model), "workflow_1")
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_KeepsSelectedHeadingVisibleWhenLinesWrap() {
	t.writeOutput("first_pre_execute_container", "a", strings.Repeat("long output ", 50))

	model := t.focus(t.selectContainer(
		t.newModel(120, 20),
		"php-1",
		t.newWorkflow("first_pre_execute_container", domain.WorkflowFailed, "a"),
		t.newWorkflow("post_execute_container", domain.WorkflowSucceeded, "b"),
	))
	model = t.press(model, tea.KeyDown)

	// The output now takes many more lines, and the heading more than one
	model, _ = model.Update(messages.ComponentSizeMsg{Width: 24, Height: 6 + headerLines})

	joined := strings.Join(strings.Fields(t.content(model)), "")
	t.Contains(joined, "▸✓post_execute_containersucceeded·1step·+1.0s")
}

func (t *ContainerTimelineModelTestSuite) TestView_WrapsLongLines() {
	output := strings.Repeat("Z", 200) + "END"
	t.writeOutput("pre_execute_container", "a", output)

	model := t.selectContainer(
		t.newModel(40, 40), "php-1", t.newWorkflow("pre_execute_container", domain.WorkflowFailed, "a"),
	)

	t.Contains(strings.Join(strings.Fields(t.content(model)), ""), output)

	for _, line := range t.shownLines(model) {
		if strings.Contains(line, "Z") {
			t.True(strings.HasPrefix(line, "      Z"), line)
		}
	}
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_EscapeReturnsToContainers() {
	_, cmd := t.newThreeWorkflowModel().Update(tea.KeyPressMsg{Code: tea.KeyEscape})

	t.Require().NotNil(cmd)
	t.Equal(messages.TimelineUnfocused{}, cmd())
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_EscapeBeforeLoaded() {
	model, _ := t.newModel(120, 20).Update(t.newContainerSelected(
		"php-1", t.newWorkflow("first", domain.WorkflowSucceeded, "a"),
	))

	_, cmd := t.focus(model).Update(tea.KeyPressMsg{Code: tea.KeyEscape})

	t.Require().NotNil(cmd)
	t.Equal(messages.TimelineUnfocused{}, cmd())
}

func (t *ContainerTimelineModelTestSuite) TestView_HeaderShowsFocus() {
	model := t.selectContainer(
		t.newModel(120, 20), "php-1", t.newWorkflow("first", domain.WorkflowSucceeded, "a"),
	)
	t.Contains(t.content(model), "php-1  enter to view")

	t.Contains(t.content(t.focus(model)), "php-1  enter to expand or collapse · esc to return")
}

func (t *ContainerTimelineModelTestSuite) newLiveModel(width int, height int) tea.Model {
	var model tea.Model = NewModel(t.activeModel, "", nil, WithLiveUpdates())
	model, _ = model.Update(messages.ComponentSizeMsg{Width: width, Height: height})

	return model
}

// receive sends an entry for a container, which happened some seconds after the first.
func (t *ContainerTimelineModelTestSuite) receive(
	model tea.Model,
	container string,
	seconds int,
	entry domain.TimelineEntry,
) tea.Model {
	entry.Time = time.Date(2026, 12, 27, 9, 0, seconds, 0, time.UTC)
	entry.Container = container
	entry.FullContainerName = "test_project-" + container

	model, cmd := model.Update(messages.TimelineEntryReceived{Entry: entry})
	t.Nil(cmd)

	return model
}

func (t *ContainerTimelineModelTestSuite) receiveStep(
	model tea.Model,
	container string,
	seconds int,
	workflow string,
	stepID string,
) tea.Model {
	return t.receive(model, container, seconds, domain.TimelineEntry{
		Kind:     domain.StepStartedEntry,
		Workflow: workflow,
		StepID:   stepID,
		Command:  "run-" + stepID,
	})
}

func (t *ContainerTimelineModelTestSuite) receiveSuccess(
	model tea.Model,
	container string,
	seconds int,
	workflow string,
) tea.Model {
	successful := true

	return t.receive(model, container, seconds, domain.TimelineEntry{
		Kind:       domain.WorkflowCompletedEntry,
		Workflow:   workflow,
		Successful: &successful,
	})
}

func (t *ContainerTimelineModelTestSuite) selectLive(model tea.Model, name string) tea.Model {
	model, cmd := model.Update(messages.ContainerSelected{
		Container: &domain.ContainerTimeline{Name: name, FullName: "test_project-" + name},
	})
	t.Nil(cmd)

	return model
}

// newLiveWorkflowsModel returns a focused model with three workflows. The last is running.
func (t *ContainerTimelineModelTestSuite) newLiveWorkflowsModel(height int) tea.Model {
	model := t.newLiveModel(120, height)

	for i, workflow := range []string{"first", "second"} {
		model = t.receiveStep(model, "php-1", i, workflow, workflow)
		model = t.receiveSuccess(model, "php-1", i, workflow)
	}

	model = t.focus(t.selectLive(model, "php-1"))
	model = t.receiveStep(model, "php-1", 2, "third", "third")
	t.Require().Len(model.(Model).workflows, 3)

	return model
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_ShowsSelectedContainer() {
	model := t.receiveStep(t.newLiveModel(120, 20), "php-1", 0, "first", "a")
	t.Contains(t.content(model), "Select a container to view its timeline")

	model = t.selectLive(model, "php-1")
	t.Equal("▾ … first incomplete · 1 step · +0.0s", t.heading(model, "first"))
	t.Contains(t.content(model), "not finished")

	model = t.receiveStep(model, "php-2", 1, "other", "b")
	t.NotContains(t.content(model), "other")

	exitCode := uint8(3)
	model = t.receive(model, "php-1", 2, domain.TimelineEntry{
		Kind: domain.StepCompletedEntry, Workflow: "first", StepID: "a", ExitCode: &exitCode,
	})
	t.Contains(t.content(model), "exit: 3, took 2.0s")
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_KeepsSelectionAndFocus() {
	// The first workflow is shown once it has a step, before those that started later
	model := t.newLiveModel(120, 20)
	model = t.receive(model, "php-1", 0, domain.TimelineEntry{Kind: domain.WorkflowStartedEntry, Workflow: "first"})
	model = t.receiveStep(model, "php-1", 1, "second", "b")
	model = t.receiveStep(model, "php-1", 2, "third", "c")
	model = t.press(t.focus(t.selectLive(model, "php-1")), tea.KeyDown)
	t.Equal("third", t.selectedName(model))

	model = t.receiveStep(model, "php-1", 3, "first", "a")

	t.Len(model.(Model).workflows, 3)
	t.Equal("third", t.selectedName(model))
	t.True(t.activeModel.IsActive("container_timeline"))
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_StaysCollapsed() {
	model := t.newLiveModel(120, 20)
	model = t.receiveStep(model, "php-1", 0, "first", "a")
	model = t.focus(t.selectLive(model, "php-1"))
	t.Equal([]string{"first"}, t.expandedNames(model))

	model = t.press(model, tea.KeyEnter)
	model = t.receiveStep(model, "php-1", 1, "first", "b")

	t.Contains(t.heading(model, "first"), "2 steps")
	t.Empty(t.expandedNames(model))
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_StaysExpanded() {
	model := t.receiveStep(t.newLiveModel(120, 20), "php-1", 0, "first", "a")
	model = t.selectLive(model, "php-1")

	model = t.receiveSuccess(model, "php-1", 1, "first")

	t.Contains(t.heading(model, "first"), "succeeded")
	t.Equal([]string{"first"}, t.expandedNames(model))
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_SelectionAndToggleKeys() {
	for _, keys := range [][2]rune{{tea.KeyDown, tea.KeyUp}, {'j', 'k'}} {
		model := t.newLiveWorkflowsModel(20)
		t.Equal("first", t.selectedName(model))

		model = t.press(model, keys[0])
		t.Equal("second", t.selectedName(model))

		model = t.press(model, tea.KeyEnter)
		t.Equal([]string{"second", "third"}, t.expandedNames(model))

		model = t.press(model, keys[1])
		t.Equal("first", t.selectedName(model))
	}

	_, cmd := t.newLiveWorkflowsModel(20).Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	t.Require().NotNil(cmd)
	t.Equal(messages.TimelineUnfocused{}, cmd())
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_ScrollKeys() {
	const height = 4

	for _, keys := range [][2]tea.KeyPressMsg{
		{{Code: tea.KeyEnd}, {Code: tea.KeyHome}},
		{{Code: 'G', Text: "G"}, {Code: 'g', Text: "g"}},
		{{Code: tea.KeyPgDown}, {Code: tea.KeyPgUp}},
		{{Code: 'd', Text: "d"}, {Code: 'u', Text: "u"}},
	} {
		model := t.newLiveWorkflowsModel(height)
		top := t.timelineLines(model)
		t.True(strings.Contains(top[0], "first"))

		model, _ = model.Update(keys[0])
		t.NotEqual(top, t.timelineLines(model))

		model, _ = model.Update(keys[1])
		t.Equal(top, t.timelineLines(model))
	}
}

func (t *ContainerTimelineModelTestSuite) receiveOutput(
	model tea.Model,
	container string,
	stepID string,
	output string,
) tea.Model {
	model, cmd := model.Update(messages.StepOutputReceived{
		FullContainerName: "test_project-" + container,
		StepID:            stepID,
		Output:            output,
	})
	t.Nil(cmd)

	return model
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_ShowsOutputOfUnfinishedStep() {
	model := t.receiveStep(t.newLiveModel(120, 20), "php-1", 0, "first", "a")
	model = t.selectLive(model, "php-1")
	t.Contains(t.content(model), "(no output)")

	model = t.receiveOutput(model, "php-1", "a", "line 1\r\n")
	t.Contains(t.content(model), "not finished")
	t.Equal("      line 1", t.shownLines(model)[2])

	// A line ending can be split between two messages
	model = t.receiveOutput(model, "php-1", "a", "line 2\r")
	model = t.receiveOutput(model, "php-1", "a", "\nline 3")
	t.Equal([]string{"      line 1", "      line 2", "      line 3"}, t.shownLines(model)[2:])
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_ShowsOutputReceivedBeforeSelection() {
	model := t.receiveStep(t.newLiveModel(120, 20), "php-1", 0, "first", "a")
	model = t.receiveStep(model, "php-2", 0, "first", "b")
	model = t.selectLive(model, "php-1")

	model = t.receiveOutput(model, "php-1", "a", "output of php-1\n")
	model = t.receiveOutput(model, "php-2", "b", "output of php-2\n")
	t.Contains(t.content(model), "output of php-1")
	t.NotContains(t.content(model), "output of php-2")

	model = t.selectLive(model, "php-2")
	t.NotContains(t.content(model), "output of php-1")
	t.Contains(t.content(model), "output of php-2")

	// It is still shown after returning to the first container
	model = t.selectLive(model, "php-1")
	t.Contains(t.content(model), "output of php-1")
}

// newAction returns an action on the container that the timeline is of.
func (t *ContainerTimelineModelTestSuite) newAction(
	action string,
	status domain.ActionStatus,
	offset time.Duration,
) domain.ActionTimeline {
	return domain.ActionTimeline{ResourceType: "Container", Action: action, Status: status, Offset: offset}
}

// receiveAction sends an entry for an action on a container.
func (t *ContainerTimelineModelTestSuite) receiveAction(
	model tea.Model,
	container string,
	seconds int,
	kind domain.TimelineEntryKind,
	action string,
) tea.Model {
	return t.receive(model, container, seconds, domain.TimelineEntry{
		Kind: kind, ResourceType: "Container", Action: action,
	})
}

// rows returns the lines shown, with single spaces.
func (t *ContainerTimelineModelTestSuite) rows(model tea.Model) []string {
	var rows []string
	for _, line := range t.shownLines(model) {
		rows = append(rows, strings.Join(strings.Fields(line), " "))
	}

	return rows
}

func (t *ContainerTimelineModelTestSuite) TestView_ShowsActionsAmongWorkflows() {
	workflow := t.newWorkflow("pre_execute_container", domain.WorkflowSucceeded, "a")
	workflow.Offset = 3 * time.Second

	selected := t.newContainerSelected("php-1", workflow)
	selected.Container.Actions = []domain.ActionTimeline{
		t.newAction("Creating", domain.ActionDone, time.Second),
		t.newAction("Starting", domain.ActionFailed, 2*time.Second),
		t.newAction("Stopping", domain.ActionInProgress, 4*time.Second),
	}

	model, cmd := t.newModel(120, 20).Update(selected)
	t.Require().NotNil(cmd)
	model, _ = model.Update(cmd())

	t.Equal([]string{
		"✓ Creating container done · +1.0s",
		"✗ Starting container failed · +2.0s",
		"▸ ✓ pre_execute_container succeeded · 1 step · +3.0s",
		"… Stopping container in progress · +4.0s",
	}, t.rows(model))
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ActionCannotBeExpanded() {
	selected := t.newContainerSelected("php-1")
	selected.Container.Actions = []domain.ActionTimeline{
		t.newAction("Creating", domain.ActionDone, time.Second),
		t.newAction("Starting", domain.ActionFailed, 2*time.Second),
	}

	model, cmd := t.newModel(120, 20).Update(selected)
	t.Require().NotNil(cmd)
	model, _ = model.Update(cmd())
	model = t.press(t.focus(model), tea.KeyDown)
	content := t.content(model)

	t.Equal(1, model.(Model).selectedIndex)
	t.Equal(content, t.content(t.press(model, tea.KeyEnter)))
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_ActionIsUpdated() {
	model := t.receiveAction(t.newLiveModel(120, 20), "php-1", 1, domain.ActionStartedEntry, "Creating")
	model = t.selectLive(model, "php-1")
	t.Equal([]string{"… Creating container in progress · +0.0s"}, t.rows(model))

	model = t.receiveAction(model, "php-1", 2, domain.ActionCompletedEntry, "Creating")
	model = t.receiveAction(model, "php-1", 3, domain.ActionStartedEntry, "Starting")
	model = t.receiveAction(model, "php-1", 4, domain.ActionFailedEntry, "")

	t.Equal([]string{
		"✓ Creating container done · +0.0s",
		"✗ Starting container failed · +2.0s",
	}, t.rows(model))
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_KeepsSelectedAction() {
	model := t.receiveAction(t.newLiveModel(120, 20), "php-1", 0, domain.ActionStartedEntry, "Creating")
	model = t.receive(model, "php-1", 1, domain.TimelineEntry{Kind: domain.WorkflowStartedEntry, Workflow: "first"})
	model = t.receiveAction(model, "php-1", 2, domain.ActionStartedEntry, "Stopping")
	model = t.press(t.focus(t.selectLive(model, "php-1")), tea.KeyDown)
	t.Equal(1, model.(Model).selectedIndex)

	// The workflow is shown once it has a step, above the selected action
	model = t.receiveStep(model, "php-1", 3, "first", "a")
	model = t.receiveAction(model, "php-1", 4, domain.ActionCompletedEntry, "Stopping")

	t.Equal(2, model.(Model).selectedIndex)
	t.Contains(t.heading(model, "first"), "▾")
	t.Contains(t.rows(model), "✓ Stopping container done · +2.0s")
}

const nothingDoneMessage = "Docker did nothing for this command"

func (t *ContainerTimelineModelTestSuite) selectOrchestrator(
	model tea.Model,
	orchestrator domain.OrchestratorTimeline,
) tea.Model {
	model, cmd := model.Update(messages.OrchestratorSelected{
		ExecutionEventName: executionEventName,
		OrchestratorName:   "Docker",
		Orchestrator:       orchestrator,
	})
	t.Nil(cmd)

	return model
}

func (t *ContainerTimelineModelTestSuite) newResourceAction(
	resourceType string,
	resource string,
	action string,
	status domain.ActionStatus,
) domain.ActionTimeline {
	return domain.ActionTimeline{
		ResourceType: resourceType, Resource: resource, Action: action, Status: status, Offset: time.Second,
	}
}

func (t *ContainerTimelineModelTestSuite) TestView_ShowsOrchestratorActions() {
	model := t.selectOrchestrator(t.newModel(120, 20), domain.OrchestratorTimeline{
		Actions: []domain.ActionTimeline{
			t.newResourceAction("Image", "php", "Building", domain.ActionDone),
			t.newResourceAction("Image", "redis:7", "Pulling", domain.ActionFailed),
			t.newResourceAction("Network", "default", "Creating", domain.ActionInProgress),
			t.newResourceAction("Volume", "data", "Removing", domain.ActionDone),
		},
	})

	t.Contains(t.content(model), "Orchestrator (Docker)  enter to view")
	t.Equal([]string{
		"✓ Building image php done · +1.0s",
		"✗ Pulling image redis:7 failed · +1.0s",
		"… Creating network default in progress · +1.0s",
		"✓ Removing volume data done · +1.0s",
	}, t.rows(model))

	t.Contains(t.content(t.focus(model)), "Orchestrator (Docker)  esc to return")
}

func (t *ContainerTimelineModelTestSuite) TestView_ShowsOrchestratorErrorsAfterActions() {
	model := t.selectOrchestrator(t.newModel(120, 20), domain.OrchestratorTimeline{
		Actions: []domain.ActionTimeline{t.newResourceAction("Image", "php", "Building", domain.ActionInProgress)},
		Errors:  []string{"Dockerfile:2\n   2 | RUN exit 3\nfailed to solve"},
	})

	t.Equal([]string{
		"  … Building image php  in progress · +1.0s",
		"Dockerfile:2",
		"   2 | RUN exit 3",
		"failed to solve",
	}, t.shownLines(model))
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ScrollsOrchestratorErrorWithoutActions() {
	lines := t.numberedLines("error", 100)
	model := t.focus(t.selectOrchestrator(t.newModel(120, 10), domain.OrchestratorTimeline{
		Errors: []string{strings.Join(lines, "\n")},
	}))
	t.Equal(lines[0], t.shownLines(model)[0])

	// There is nothing to expand
	model = t.press(model, tea.KeyEnter)

	shown := t.shownLines(t.press(model, tea.KeyEnd))
	t.Equal(lines[99], shown[len(shown)-1])
	t.NotEqual(lines[0], t.shownLines(t.press(model, tea.KeyPgDown))[0])
}

func (t *ContainerTimelineModelTestSuite) TestView_OrchestratorWithNothingToShow() {
	model := t.selectOrchestrator(t.newModel(120, 20), domain.OrchestratorTimeline{})
	t.Contains(t.content(model), nothingDoneMessage)

	model, _ = model.Update(messages.ContainerDeselected{})
	t.NotContains(t.content(model), nothingDoneMessage)
}

func (t *ContainerTimelineModelTestSuite) TestUpdate_ReplacesOrchestratorWithContainer() {
	model := t.selectOrchestrator(t.newModel(120, 20), domain.OrchestratorTimeline{Errors: []string{"mock error"}})
	t.Contains(t.content(model), "mock error")

	model = t.selectContainer(model, "php-1", t.newWorkflow("first", domain.WorkflowSucceeded, "a"))

	t.NotContains(t.content(model), "mock error")
	t.Contains(t.content(model), "php-1")
}

func (t *ContainerTimelineModelTestSuite) receiveEntry(model tea.Model, entry domain.TimelineEntry) tea.Model {
	entry.Time = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	model, cmd := model.Update(messages.TimelineEntryReceived{Entry: entry})
	t.Nil(cmd)

	return model
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_ShowsOrchestrator() {
	model := t.selectOrchestrator(t.newLiveModel(120, 20), domain.OrchestratorTimeline{})
	t.Contains(t.content(model), nothingDoneMessage)

	model = t.receiveEntry(model, domain.TimelineEntry{
		Kind: domain.ActionStartedEntry, ResourceType: "Image", Resource: "php", Action: "Building",
	})
	model = t.receiveAction(model, "php-1", 0, domain.ActionStartedEntry, "Creating")
	t.Contains(t.content(model), "Orchestrator (Docker)")
	t.Equal([]string{"… Building image php in progress · +0.0s"}, t.rows(model))

	model = t.receiveEntry(model, domain.TimelineEntry{Kind: domain.OrchestratorFailedEntry, Error: "failed to solve"})
	t.Contains(t.content(model), "failed to solve")
}

func (t *ContainerTimelineModelTestSuite) TestLiveUpdates_OrchestratorStaysShownWithoutWorkflows() {
	model := t.receiveEntry(t.newLiveModel(120, 20), domain.TimelineEntry{
		Kind: domain.OrchestratorFailedEntry, Error: "failed to solve",
	})
	model = t.selectOrchestrator(model, domain.OrchestratorTimeline{})

	model, _ = model.Update(messages.ExecutionEventEnded{})

	t.Contains(t.content(model), "failed to solve")
	t.NotContains(t.content(model), "No workflows ran")
}
