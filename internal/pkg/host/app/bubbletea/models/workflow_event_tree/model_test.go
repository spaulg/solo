package workflow_event_tree

import (
	"fmt"
	"path/filepath"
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

const executionEventName = "2026-11-16T19-48-40.655095032Z"
const containerCount = 6

func TestWorkflowEventTreeModelTestSuite(t *testing.T) {
	suite.Run(t, new(WorkflowEventTreeModelTestSuite))
}

type WorkflowEventTreeModelTestSuite struct {
	suite.Suite

	auditLogsPath string
	activeModel   *layout.ActiveModel
}

func (t *WorkflowEventTreeModelTestSuite) SetupTest() {
	t.auditLogsPath = t.T().TempDir()
	containerStepMapRepository := repository.NewJSONFileRepository[domain.ContainerStepMap]()

	for workflowName, prefix := range map[string]string{
		"first_pre_start_container": "early",
		"pre_start_container":       "late",
	} {
		stepMap := domain.NewWorkflowContainerStepMap()
		for i := 1; i <= containerCount; i++ {
			stepMap.AppendStep(fmt.Sprintf("%s-%d", prefix, i), "STEP")
		}

		t.Require().NoError(containerStepMapRepository.Save(
			filepath.Join(t.auditLogsPath, executionEventName, workflowName, "container_step_map.meta.json"),
			stepMap,
		))
	}
}

// newModel returns a loaded tree with its first row selected.
func (t *WorkflowEventTreeModelTestSuite) newModel(width int, height int) tea.Model {
	t.activeModel = layout.NewActiveModel()

	var model tea.Model = NewModel(
		t.activeModel,
		t.auditLogsPath,
		repository.NewJSONFileRepository[domain.ContainerStepMap](),
	)

	model, _ = model.Update(messages.ComponentSizeMsg{Width: width, Height: height})
	model, cmd := model.Update(messages.ExecutionEventHighlighted{ExecutionEvent: executionEventName})
	model, _ = model.Update(cmd())
	model, _ = model.Update(messages.ExecutionEventSelected{ExecutionEvent: executionEventName})

	return model
}

func (t *WorkflowEventTreeModelTestSuite) press(model tea.Model, code rune) (tea.Model, string) {
	model, cmd := model.Update(tea.KeyPressMsg{Code: code})
	if cmd == nil {
		return model, ""
	}

	selected, ok := cmd().(messages.WorkflowEventSelected)
	t.Require().True(ok)

	return model, selected.ContainerName
}

func (t *WorkflowEventTreeModelTestSuite) lines(model tea.Model) []string {
	return strings.Split(ansi.Strip(model.View().Content), "\n")
}

func (t *WorkflowEventTreeModelTestSuite) walk(model tea.Model, code rune, height int) (tea.Model, []string) {
	var visited []string

	for {
		updated, containerName := t.press(model, code)
		if containerName == "" {
			return updated, visited
		}

		model = updated
		visited = append(visited, containerName)

		t.Len(t.lines(model), height)
		t.Contains(strings.Join(t.lines(model), "\n"), containerName)
	}
}

func (t *WorkflowEventTreeModelTestSuite) TestView_ShowsWholeTreeWhenItFits() {
	content := strings.Join(t.lines(t.newModel(40, 30)), "\n")

	t.Contains(content, "first_pre_start_container")
	t.Contains(content, "early-1")
	t.Contains(content, "pre_start_container")
	t.Contains(content, "late-6")
}

func (t *WorkflowEventTreeModelTestSuite) TestView_KeepsSelectionVisible() {
	model, visited := t.walk(t.newModel(40, 5), tea.KeyDown, 5)

	t.Len(visited, containerCount*2-1)
	t.Equal("late-6", visited[len(visited)-1])

	model, visited = t.walk(model, tea.KeyUp, 5)

	t.Len(visited, containerCount*2-1)
	t.Equal("early-1", visited[len(visited)-1])
	t.Contains(strings.Join(t.lines(model), "\n"), "first_pre_start_container")
}

func (t *WorkflowEventTreeModelTestSuite) TestView_KeepsSelectionVisibleWhenNamesWrap() {
	// Workflow names are wider than the pane, so take more than one line
	_, visited := t.walk(t.newModel(17, 5), tea.KeyDown, 5)

	t.Equal("late-6", visited[len(visited)-1])
}

func (t *WorkflowEventTreeModelTestSuite) TestView_KeepsSelectionVisibleAfterResize() {
	model, _ := t.walk(t.newModel(40, 30), tea.KeyDown, 30)

	model, _ = model.Update(messages.ComponentSizeMsg{Width: 40, Height: 4})
	t.Len(t.lines(model), 4)
	t.Contains(strings.Join(t.lines(model), "\n"), "late-6")

	// Growing again leaves no unused space below the tree
	model, _ = model.Update(messages.ComponentSizeMsg{Width: 40, Height: 30})
	t.Contains(strings.Join(t.lines(model), "\n"), "early-1")
}

func (t *WorkflowEventTreeModelTestSuite) TestView_ReturnsToTopForAnotherExecutionEvent() {
	model, _ := t.walk(t.newModel(40, 5), tea.KeyDown, 5)

	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	model, cmd := model.Update(messages.ExecutionEventHighlighted{ExecutionEvent: executionEventName})
	model, _ = model.Update(cmd())

	t.Contains(strings.Join(t.lines(model), "\n"), "early-1")
}

func (t *WorkflowEventTreeModelTestSuite) TestView_Golden() {
	model, _ := t.press(t.newModel(40, 20), tea.KeyDown)

	teatest.RequireEqualOutput(t.T(), []byte(model.View().Content))
}

func (t *WorkflowEventTreeModelTestSuite) TestUpdate_LoadsWithoutSelecting() {
	var model tea.Model = t.newEmptyModel()

	model, cmd := model.Update(messages.ExecutionEventHighlighted{ExecutionEvent: executionEventName})
	model, cmd = model.Update(cmd())

	t.Nil(cmd)
	t.Contains(strings.Join(t.lines(model), "\n"), "early-1")
}

func (t *WorkflowEventTreeModelTestSuite) TestUpdate_ListsInDefinitionThenNameOrder() {
	content := strings.Join(t.lines(t.newModel(40, 30)), "\n")

	last := -1
	for _, name := range []string{"first_pre_start_container", "early-1", "early-6", "─ pre_start_container", "late-1", "late-6"} {
		position := strings.Index(content, name)
		t.Greater(position, last, name)
		last = position
	}
}

func (t *WorkflowEventTreeModelTestSuite) TestUpdate_SelectsFirstRow() {
	var model tea.Model = t.newEmptyModel()

	model, cmd := model.Update(messages.ExecutionEventHighlighted{ExecutionEvent: executionEventName})
	model, _ = model.Update(cmd())
	_, cmd = model.Update(messages.ExecutionEventSelected{ExecutionEvent: executionEventName})

	t.Require().NotNil(cmd)
	t.Equal(messages.WorkflowEventSelected{
		ExecutionEventName: executionEventName,
		WorkflowName:       "first_pre_start_container",
		ContainerName:      "early-1",
	}, cmd())
}

func (t *WorkflowEventTreeModelTestSuite) TestUpdate_MovementKeys() {
	model := t.newModel(40, 30)

	for _, step := range []struct {
		code     rune
		expected string
	}{
		{tea.KeyUp, ""},
		{tea.KeyDown, "early-2"},
		{'j', "early-3"},
		{'k', "early-2"},
		{tea.KeyUp, "early-1"},
	} {
		var containerName string
		model, containerName = t.press(model, step.code)

		t.Equal(step.expected, containerName)
	}
}

func (t *WorkflowEventTreeModelTestSuite) TestUpdate_EnterFocusesOutput() {
	_, cmd := t.newModel(40, 30).Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	t.Require().NotNil(cmd)
	t.Equal(messages.WorkflowEventOutputFocused{}, cmd())
}

func (t *WorkflowEventTreeModelTestSuite) TestUpdate_EscapeDeselects() {
	model, cmd := t.newModel(40, 30).Update(tea.KeyPressMsg{Code: tea.KeyEscape})

	t.Require().NotNil(cmd)
	t.Equal(messages.ExecutionEventDeselected{}, cmd())

	// Nothing is left to navigate until an execution event is selected again
	for _, code := range []rune{tea.KeyDown, tea.KeyUp, tea.KeyEnter} {
		_, cmd = model.Update(tea.KeyPressMsg{Code: code})
		t.Nil(cmd)
	}
}

func (t *WorkflowEventTreeModelTestSuite) TestUpdate_IgnoresKeysWhenNotActive() {
	model := t.newModel(40, 30)
	t.activeModel.SetActiveModel("workflow_event_output")

	_, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	t.Nil(cmd)

	model, _ = model.Update(messages.WorkflowEventOutputUnfocused{})
	_, containerName := t.press(model, tea.KeyDown)
	t.Equal("early-2", containerName)
}

func (t *WorkflowEventTreeModelTestSuite) newEmptyModel() Model {
	t.activeModel = layout.NewActiveModel()

	model := NewModel(t.activeModel, t.auditLogsPath, repository.NewJSONFileRepository[domain.ContainerStepMap]())
	updated, _ := model.Update(messages.ComponentSizeMsg{Width: 40, Height: 30})

	return updated.(Model)
}
