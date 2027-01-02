package execution_event_overview

import (
	"path/filepath"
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
const noWorkflowsMessage = "No workflows ran for this command"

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
	t.activeModel.SetActiveModel("execution_event_history")

	// A command that found every service already running
	timelineRepository := repository.NewJSONLinesRepository[domain.TimelineEntry]()
	for _, kind := range []domain.TimelineEntryKind{domain.RunCompletedEntry} {
		t.Require().NoError(timelineRepository.Append(
			filepath.Join(t.auditLogsPath, executionEventName, "events.jsonl"),
			domain.TimelineEntry{Time: time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC), Kind: kind},
		))
	}
}

// send sends a message to the model, followed by those it causes.
func (t *ExecutionEventOverviewModelTestSuite) send(model tea.Model, msg tea.Msg) tea.Model {
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, cmd := range batch {
			model = t.send(model, cmd())
		}

		return model
	}

	model, cmd := model.Update(msg)
	if cmd == nil {
		return model
	}

	return t.send(model, cmd())
}

func (t *ExecutionEventOverviewModelTestSuite) TestView_WithoutWorkflows() {
	var model tea.Model = NewModel(
		t.activeModel,
		t.auditLogsPath,
		repository.NewJSONFileRepository[*domain.ExecutionEvent](),
		repository.NewJSONLinesRepository[domain.TimelineEntry](),
		repository.NewAppendFileStore(),
	)

	model = t.send(model, messages.ComponentSizeMsg{Width: 120, Height: 20})
	t.NotContains(ansi.Strip(model.View().Content), noWorkflowsMessage)

	model = t.send(model, messages.ExecutionEventHighlighted{ExecutionEvent: executionEventName})
	t.Contains(ansi.Strip(model.View().Content), noWorkflowsMessage)

	model = t.send(model, messages.ExecutionEventSelected{ExecutionEvent: executionEventName})
	t.Contains(ansi.Strip(model.View().Content), noWorkflowsMessage)

	// The command is still highlighted after returning to the list of commands
	model = t.send(model, tea.KeyPressMsg{Code: tea.KeyEscape})
	t.Contains(ansi.Strip(model.View().Content), noWorkflowsMessage)
}
