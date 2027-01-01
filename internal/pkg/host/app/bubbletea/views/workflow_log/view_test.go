package workflow_log

import (
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/suite"

	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/infra/repository"
	"github.com/spaulg/solo/test/mocks/host/domain/compose"
)

const workflowName = "pre_execute_container"

func TestViewTestSuite(t *testing.T) {
	suite.Run(t, new(ViewTestSuite))
}

type ViewTestSuite struct {
	suite.Suite

	auditLogsPath string
	view          tea.Model
}

func (t *ViewTestSuite) SetupTest() {
	t.auditLogsPath = t.T().TempDir()

	t.recordCommand("2026-12-27T09-00-00.1Z", "", "nginx-1")
	t.recordCommand("2026-12-27T10-00-00.1Z", "Docker", "php-1", "php-2")

	mockProject := &compose.MockProject{}
	mockProject.On("ResolveStateDirectory", "audit_logs").Return(t.auditLogsPath)

	view, err := NewView(&context.CliContext{Project: mockProject})
	t.Require().NoError(err)

	t.view = view
	t.send(tea.WindowSizeMsg{Width: 160, Height: 40})
	t.send(t.view.Init()())
}

// recordCommand records a command that ran a workflow in each container.
func (t *ViewTestSuite) recordCommand(id string, orchestratorName string, containers ...string) {
	event := domain.NewExecutionEvent("solo start", []string{}, orchestratorName)
	event.MarkComplete(nil)
	t.Require().NoError(repository.NewJSONFileRepository[*domain.ExecutionEvent]().Save(
		filepath.Join(t.auditLogsPath, id, "event.json"),
		event,
	))

	successful := true
	for _, container := range containers {
		for _, entry := range []domain.TimelineEntry{
			{Kind: domain.WorkflowStartedEntry},
			{Kind: domain.StepStartedEntry, StepID: container, Command: "true"},
			{Kind: domain.WorkflowCompletedEntry, Successful: &successful},
		} {
			entry.Time = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
			entry.Container = container
			entry.FullContainerName = "test_project-" + container
			entry.Workflow = workflowName

			t.Require().NoError(repository.NewJSONLinesRepository[domain.TimelineEntry]().Append(
				filepath.Join(t.auditLogsPath, id, "events.jsonl"),
				entry,
			))
		}
	}
}

// send sends a message to the view, followed by those it causes.
func (t *ViewTestSuite) send(msg tea.Msg) {
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, cmd := range batch {
			t.send(cmd())
		}

		return
	}

	var cmd tea.Cmd
	t.view, cmd = t.view.Update(msg)

	if cmd != nil {
		t.send(cmd())
	}
}

func (t *ViewTestSuite) press(code rune) string {
	t.send(tea.KeyPressMsg{Code: code})

	return ansi.Strip(t.view.View().Content)
}

func (t *ViewTestSuite) TestUpdate_MovesFocusBetweenPanes() {
	const listFocused = "  enter to view"
	const timelineFocused = "  enter to expand or collapse"
	const commandsFocused = "Select a container to view its timeline"

	content := ansi.Strip(t.view.View().Content)
	t.Contains(content, "✓ php-2")
	t.Contains(content, commandsFocused)

	// The root entry is selected first, which has no timeline
	content = t.press(tea.KeyEnter)
	t.Contains(content, commandsFocused)
	t.NotContains(content, listFocused)

	t.Contains(t.press(tea.KeyDown), "php-1"+listFocused)

	// Moving back to the root entry keeps the focus in the list
	content = t.press(tea.KeyUp)
	t.Contains(content, commandsFocused)
	t.NotContains(content, listFocused)

	t.Contains(t.press(tea.KeyDown), "php-1"+listFocused)
	t.Contains(t.press(tea.KeyDown), "php-2"+listFocused)

	content = t.press(tea.KeyEnter)
	t.Contains(content, "php-2"+timelineFocused)
	t.Contains(content, workflowName)

	t.Contains(t.press(tea.KeyEscape), "php-2"+listFocused)
	t.Contains(t.press(tea.KeyEscape), commandsFocused)

	// The keys act on the list of commands again
	content = t.press(tea.KeyDown)
	t.Contains(content, "✓ nginx-1")
	t.NotContains(content, "php-2")
}

func (t *ViewTestSuite) TestView_ShowsOrchestratorOfHighlightedCommand() {
	t.Contains(ansi.Strip(t.view.View().Content), "Orchestrator (Docker)")

	// The orchestrator of the other command was not recorded
	content := t.press(tea.KeyDown)
	t.Contains(content, "Orchestrator")
	t.NotContains(content, "Orchestrator (")
}
