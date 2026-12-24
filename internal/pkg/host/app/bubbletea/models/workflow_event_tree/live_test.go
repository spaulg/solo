package workflow_event_tree

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/suite"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/infra/repository"
)

func TestLiveWorkflowEventTreeTestSuite(t *testing.T) {
	suite.Run(t, new(LiveWorkflowEventTreeTestSuite))
}

type LiveWorkflowEventTreeTestSuite struct {
	suite.Suite

	activeModel *layout.ActiveModel
	model       tea.Model
	selected    []string
}

func (t *LiveWorkflowEventTreeTestSuite) SetupTest() {
	t.activeModel = layout.NewActiveModel()
	t.selected = nil
	t.model = NewModel(
		t.activeModel,
		t.T().TempDir(),
		repository.NewJSONFileRepository[domain.ContainerStepMap](),
		WithLive(executionEventName),
	)

	t.resize(60, 30)
}

func (t *LiveWorkflowEventTreeTestSuite) send(msg tea.Msg) {
	var cmd tea.Cmd
	t.model, cmd = t.model.Update(msg)

	if cmd == nil {
		return
	}

	if selected, ok := cmd().(messages.WorkflowEventSelected); ok {
		t.Equal(executionEventName, selected.ExecutionEventName)
		t.selected = append(t.selected, selected.WorkflowName+"/"+selected.ContainerName)
	}
}

func (t *LiveWorkflowEventTreeTestSuite) resize(width int, height int) {
	t.send(messages.ComponentSizeMsg{Width: width, Height: height})
}

func (t *LiveWorkflowEventTreeTestSuite) update(
	workflowName string,
	containerName string,
	state messages.WorkflowContainerState,
	detail string,
) {
	t.send(messages.WorkflowContainerUpdated{
		WorkflowName:  workflowName,
		ContainerName: containerName,
		State:         state,
		Detail:        detail,
	})
}

func (t *LiveWorkflowEventTreeTestSuite) running(workflowName string, containerName string) {
	t.update(workflowName, containerName, messages.WorkflowContainerRunning, "")
}

func (t *LiveWorkflowEventTreeTestSuite) press(code rune) {
	t.send(tea.KeyPressMsg{Code: code})
}

func (t *LiveWorkflowEventTreeTestSuite) view() string {
	return ansi.Strip(t.model.View().Content)
}

// line returns the only line of the view that contains the text.
func (t *LiveWorkflowEventTreeTestSuite) line(text string) string {
	var found []string

	for _, line := range strings.Split(t.view(), "\n") {
		if strings.Contains(line, text) {
			found = append(found, strings.TrimSpace(line))
		}
	}

	t.Require().Len(found, 1, text)

	return found[0]
}

func (t *LiveWorkflowEventTreeTestSuite) assertOrder(names ...string) {
	last := -1
	for _, name := range names {
		position := strings.Index(t.view(), name)
		t.Greater(position, last, name)
		last = position
	}
}

func (t *LiveWorkflowEventTreeTestSuite) TestEntriesAreAddedAndUpdated() {
	t.running("pre_start_container", "php-1")
	t.Contains(t.line("php-1"), "running")

	t.update("pre_start_container", "php-1", messages.WorkflowContainerSucceeded, "")
	t.Contains(t.line("php-1"), "succeeded")
	t.NotContains(t.view(), "running")
}

func (t *LiveWorkflowEventTreeTestSuite) TestReplicasAreListedSeparately() {
	t.running("first_pre_start_container", "php-1")
	t.update("first_pre_start_container", "php-2", messages.WorkflowContainerFailed, "exit 2")
	t.update("first_pre_start_container", "php-3", messages.WorkflowContainerSucceeded, "")

	t.Contains(t.line("php-1"), "running")
	t.Contains(t.line("php-2"), "failed (exit 2)")
	t.Contains(t.line("php-3"), "succeeded")
}

func (t *LiveWorkflowEventTreeTestSuite) TestWorkflowsFollowDefinitionOrder() {
	t.running("post_start_container", "php-1")
	t.running("first_pre_start_container", "php-1")
	t.running("pre_stop_container", "php-1")

	t.assertOrder("pre_stop_container", "first_pre_start_container", "post_start_container")
}

func (t *LiveWorkflowEventTreeTestSuite) TestWaitingContainers() {
	t.send(messages.WaitingContainersChanged{ContainerNames: []string{"web-1", "php-1"}})
	t.assertOrder("waiting", "php-1", "web-1")

	t.running("pre_start_container", "php-1")
	t.send(messages.WaitingContainersChanged{ContainerNames: []string{"web-1"}})
	t.assertOrder("pre_start_container", "php-1", "waiting", "web-1")

	t.send(messages.WaitingContainersChanged{})
	t.NotContains(t.view(), "waiting")
	t.NotContains(t.view(), "web-1")
}

func (t *LiveWorkflowEventTreeTestSuite) TestStatesAreReadableWithoutColour() {
	t.update("pre_stop_container", "php-1", messages.WorkflowContainerWarning, "timed out")
	t.running("pre_start_container", "app-1")
	t.update("pre_start_container", "db-1", messages.WorkflowContainerSucceeded, "")
	t.update("pre_start_container", "php-1", messages.WorkflowContainerFailed, "exit 2")
	t.send(messages.WaitingContainersChanged{ContainerNames: []string{"web-1"}})

	teatest.RequireEqualOutput(t.T(), []byte(t.view()))
}

func (t *LiveWorkflowEventTreeTestSuite) TestFirstEntryIsPreSelected() {
	t.send(messages.WaitingContainersChanged{ContainerNames: []string{"php-1"}})
	t.Empty(t.selected)

	t.running("pre_start_container", "php-1")
	t.Equal([]string{"pre_start_container/php-1"}, t.selected)
	t.True(t.activeModel.IsActive("workflow_event_tree"))
}

func (t *LiveWorkflowEventTreeTestSuite) TestSelectionIsKeptWhenEntriesAreAdded() {
	t.running("pre_start_container", "php-2")
	t.running("pre_start_container", "php-1")
	t.running("first_pre_start_container", "web-1")
	t.running("post_start_container", "php-1")
	t.update("pre_start_container", "php-2", messages.WorkflowContainerFailed, "exit 1")

	t.Equal([]string{"pre_start_container/php-2"}, t.selected)

	// Movement continues from the selection, wherever it now is
	t.press(tea.KeyUp)
	t.press(tea.KeyUp)
	t.Equal([]string{
		"pre_start_container/php-2",
		"pre_start_container/php-1",
		"first_pre_start_container/web-1",
	}, t.selected)
}

func (t *LiveWorkflowEventTreeTestSuite) TestEscapeDoesNothing() {
	t.running("pre_start_container", "php-1")
	t.running("pre_start_container", "php-2")
	before := t.model.View().Content

	_, cmd := t.model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	t.Nil(cmd)

	t.press(tea.KeyEscape)
	t.Equal(before, t.model.View().Content)

	t.press(tea.KeyDown)
	t.Equal("pre_start_container/php-2", t.selected[len(t.selected)-1])
}

func (t *LiveWorkflowEventTreeTestSuite) TestKeysDoNothingWithoutEntries() {
	t.send(messages.WaitingContainersChanged{ContainerNames: []string{"php-1"}})

	for _, code := range []rune{tea.KeyUp, tea.KeyDown, tea.KeyEnter, tea.KeyEscape} {
		_, cmd := t.model.Update(tea.KeyPressMsg{Code: code})
		t.Nil(cmd)
	}
}

func (t *LiveWorkflowEventTreeTestSuite) TestEveryRowCanBeReached() {
	t.resize(60, 4)

	var waiting []string
	for i := 1; i <= 6; i++ {
		t.running("pre_start_container", fmt.Sprintf("php-%d", i))
		waiting = append(waiting, fmt.Sprintf("web-%d", i))
	}
	t.send(messages.WaitingContainersChanged{ContainerNames: waiting})

	for i := 1; i <= 6; i++ {
		t.Contains(t.view(), fmt.Sprintf("php-%d", i))
		t.press(tea.KeyDown)
	}

	// Waiting containers cannot be selected, but can be scrolled to
	for range 20 {
		t.press(tea.KeyDown)
	}

	t.Contains(t.view(), "web-6")
	t.Equal("pre_start_container/php-6", t.selected[len(t.selected)-1])
	t.Len(strings.Split(t.view(), "\n"), 4)

	// Going back shows the selection again before moving it
	for range 7 {
		t.press(tea.KeyUp)
	}

	t.Contains(t.view(), "php-6")
	t.Equal("pre_start_container/php-6", t.selected[len(t.selected)-1])

	t.press(tea.KeyUp)
	t.Equal("pre_start_container/php-5", t.selected[len(t.selected)-1])
	t.Contains(t.view(), "php-5")
}

func (t *LiveWorkflowEventTreeTestSuite) TestSelectionStaysVisibleAsRowsAreAdded() {
	t.resize(60, 4)
	t.running("pre_start_container", "php-9")

	for i := 1; i <= 8; i++ {
		t.running("pre_start_container", fmt.Sprintf("php-%d", i))
		t.running("pre_stop_container", fmt.Sprintf("web-%d", i))
		t.Contains(t.view(), "php-9")
	}
}
