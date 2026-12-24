package execution_event_overview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/suite"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/infra/repository"
)

const executionEventName = "2026-11-16T19-48-40.655095032Z"

func TestExecutionEventOverviewModelTestSuite(t *testing.T) {
	suite.Run(t, new(ExecutionEventOverviewModelTestSuite))
}

type ExecutionEventOverviewModelTestSuite struct {
	suite.Suite

	auditLogsPath string
	activeModel   *layout.ActiveModel
}

func (t *ExecutionEventOverviewModelTestSuite) SetupTest() {
	t.auditLogsPath = t.T().TempDir()
	t.activeModel = layout.NewActiveModel()

	workflowPath := filepath.Join(t.auditLogsPath, executionEventName, "pre_start_container")

	t.Require().NoError(repository.NewJSONFileRepository[domain.ContainerStepMap]().Save(
		filepath.Join(workflowPath, "container_step_map.meta.json"),
		domain.ContainerStepMap{"php-1": {"STEP1"}, "web-1": {"STEP2"}},
	))

	for stepID, output := range map[string]string{"STEP1": "php output", "STEP2": "web output"} {
		t.Require().NoError(repository.NewJSONFileRepository[*domain.WorkflowStepLogMeta]().Save(
			filepath.Join(workflowPath, stepID+".meta.json"),
			&domain.WorkflowStepLogMeta{Command: "true"},
		))
		t.Require().NoError(os.WriteFile(filepath.Join(workflowPath, stepID+".out"), []byte(output), 0600))
	}
}

func (t *ExecutionEventOverviewModelTestSuite) newModel() tea.Model {
	return NewModel(
		t.activeModel,
		t.auditLogsPath,
		repository.NewJSONFileRepository[domain.ContainerStepMap](),
		repository.NewJSONFileRepository[*domain.WorkflowStepLogMeta](),
		repository.NewAppendFileStore(),
	)
}

// send updates the model, then does the same for every message that results.
func (t *ExecutionEventOverviewModelTestSuite) send(model tea.Model, msg tea.Msg) tea.Model {
	model, cmd := model.Update(msg)

	return t.run(model, cmd)
}

func (t *ExecutionEventOverviewModelTestSuite) run(model tea.Model, cmd tea.Cmd) tea.Model {
	if cmd == nil {
		return model
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, batched := range batch {
			model = t.run(model, batched)
		}

		return model
	}

	return t.send(model, msg)
}

func (t *ExecutionEventOverviewModelTestSuite) TestResizing() {
	model := t.newModel()

	for _, size := range []messages.ComponentSizeMsg{
		{Width: 120, Height: 20},
		{Width: 60, Height: 10},
		{Width: 200, Height: 40},
	} {
		model = t.send(model, size)

		width, height := lipgloss.Size(model.View().Content)
		t.Equal(size.Width, width)
		t.Equal(size.Height, height)
	}
}

func (t *ExecutionEventOverviewModelTestSuite) TestSelectionAndFocus() {
	model := t.send(t.newModel(), messages.ComponentSizeMsg{Width: 160, Height: 20})
	model = t.send(model, messages.ExecutionEventHighlighted{ExecutionEvent: executionEventName})
	model = t.send(model, messages.ExecutionEventSelected{ExecutionEvent: executionEventName})

	t.True(t.activeModel.IsActive("workflow_event_tree"))
	t.Contains(t.view(model), "php output")

	model = t.send(model, tea.KeyPressMsg{Code: tea.KeyDown})
	t.Contains(t.view(model), "web output")
	t.NotContains(t.view(model), "php output")

	model = t.send(model, tea.KeyPressMsg{Code: tea.KeyEnter})
	t.True(t.activeModel.IsActive("workflow_event_output"))

	// The tree does not move while the output has focus
	model = t.send(model, tea.KeyPressMsg{Code: tea.KeyUp})
	t.Contains(t.view(model), "web output")

	model = t.send(model, tea.KeyPressMsg{Code: tea.KeyEscape})
	t.True(t.activeModel.IsActive("workflow_event_tree"))

	model = t.send(model, tea.KeyPressMsg{Code: tea.KeyUp})
	t.Contains(t.view(model), "php output")
}

func (t *ExecutionEventOverviewModelTestSuite) view(model tea.Model) string {
	return strings.Join(strings.Fields(ansi.Strip(model.View().Content)), " ")
}
