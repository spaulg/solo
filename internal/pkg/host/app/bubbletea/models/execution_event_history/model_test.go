package execution_event_history

import (
	"errors"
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
	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/infra/repository"
	"github.com/spaulg/solo/test/mocks/host/domain/compose"
)

func TestExecutionEventHistoryModelTestSuite(t *testing.T) {
	suite.Run(t, new(ExecutionEventHistoryModelTestSuite))
}

type ExecutionEventHistoryModelTestSuite struct {
	suite.Suite

	auditLogsPath            string
	executionEventRepository *repository.JSONFileRepository[*domain.ExecutionEvent]
}

func (t *ExecutionEventHistoryModelTestSuite) SetupTest() {
	t.auditLogsPath = t.T().TempDir()
	t.executionEventRepository = repository.NewJSONFileRepository[*domain.ExecutionEvent]()
}

func (t *ExecutionEventHistoryModelTestSuite) saveEvent(id string, event *domain.ExecutionEvent) {
	t.Require().NoError(t.executionEventRepository.Save(filepath.Join(t.auditLogsPath, id, "event.json"), event))
}

func (t *ExecutionEventHistoryModelTestSuite) saveCompletedEvent(id string, commandPath string, err error) {
	event := domain.NewExecutionEvent(time.Now(), commandPath, []string{})
	event.MarkComplete(err)
	t.saveEvent(id, event)
}

// saveDirectoryWithoutRecord leaves what a failed clean could leave behind.
func (t *ExecutionEventHistoryModelTestSuite) saveDirectoryWithoutRecord(id string) {
	t.Require().NoError(os.MkdirAll(filepath.Join(t.auditLogsPath, id, "pre_destroy_container"), 0700))
}

// newModel returns a model that has loaded the recorded commands.
func (t *ExecutionEventHistoryModelTestSuite) newModel() tea.Model {
	mockProject := &compose.MockProject{}
	mockProject.On("ResolveStateDirectory", "audit_logs").Return(t.auditLogsPath)

	var model tea.Model = NewModel(
		&context.CliContext{Project: mockProject},
		layout.NewActiveModel(),
		t.executionEventRepository,
		WithActive(),
	)

	model, _ = model.Update(messages.ComponentSizeMsg{Width: 200, Height: 10})
	model, _ = model.Update(model.Init()())

	return model
}

// rows returns the listed commands as plain text, without the header.
func (t *ExecutionEventHistoryModelTestSuite) rows(model tea.Model) []string {
	rows := make([]string, 0)

	for _, line := range strings.Split(ansi.Strip(model.View().Content), "\n")[1:] {
		if strings.TrimSpace(line) != "" {
			rows = append(rows, line)
		}
	}

	return rows
}

func (t *ExecutionEventHistoryModelTestSuite) TestView_ShowsStatusOfEachCommand() {
	t.saveEvent("2026-12-27T09-00-00.1Z", domain.NewExecutionEvent(time.Now(), "solo start", []string{}))
	t.saveCompletedEvent("2026-12-27T10-00-00.1Z", "solo stop", nil)
	t.saveCompletedEvent("2026-12-27T11-00-00.1Z", "solo rebuild", errors.New("mock command error"))

	rows := t.rows(t.newModel())
	t.Require().Len(rows, 3)

	t.Regexp(`solo rebuild\s+failed\s+mock command error\s*$`, rows[0])
	t.Regexp(`solo stop\s+succeeded\s*$`, rows[1])
	t.Regexp(`solo start\s+interrupted\s*$`, rows[2])
}

func (t *ExecutionEventHistoryModelTestSuite) TestView_LeavesOutDirectoryWithoutRecord() {
	t.saveCompletedEvent("2026-12-27T09-00-00.1Z", "solo start", nil)
	t.saveDirectoryWithoutRecord("2026-12-27T10-00-00.1Z")
	t.saveCompletedEvent("2026-12-27T11-00-00.1Z", "solo stop", nil)

	rows := t.rows(t.newModel())
	t.Require().Len(rows, 2)

	t.Contains(rows[0], "solo stop")
	t.Contains(rows[1], "solo start")
}

func (t *ExecutionEventHistoryModelTestSuite) TestUpdate_OnlyDirectoryWithoutRecord() {
	t.saveDirectoryWithoutRecord("2026-12-27T10-00-00.1Z")

	model := t.newModel()
	t.Empty(t.rows(model))

	for _, code := range []rune{tea.KeyUp, tea.KeyDown, tea.KeyPgUp, tea.KeyPgDown, tea.KeyEnter} {
		var cmd tea.Cmd
		model, cmd = model.Update(tea.KeyPressMsg{Code: code})
		t.Nil(cmd)
	}

	t.Empty(t.rows(model))
}
