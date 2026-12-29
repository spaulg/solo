package audit

import (
	gocontext "context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	progress2 "github.com/spaulg/solo/internal/pkg/common/domain/container/progress"
	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
	"github.com/spaulg/solo/internal/pkg/host/infra/container/progress"
	"github.com/spaulg/solo/internal/pkg/host/infra/repository"
	"github.com/spaulg/solo/test/mocks/host/domain/compose"
	mock_repository "github.com/spaulg/solo/test/mocks/host/infra/repository"
	"github.com/spaulg/solo/test/mocks/logging"
)

func TestStateDirectoryAuditorTestSuite(t *testing.T) {
	suite.Run(t, new(StateDirectoryAuditorTestSuite))
}

type StateDirectoryAuditorTestSuite struct {
	suite.Suite

	stateDirectory  string
	outputDirectory string
	auditor         *StateDirectoryAuditor

	// now is the time given by the auditor's clock
	now time.Time
}

func (t *StateDirectoryAuditorTestSuite) SetupTest() {
	t.stateDirectory = t.T().TempDir()
	t.outputDirectory = filepath.Join(t.stateDirectory, "audit_logs", "2026-12-27T09-00-00Z")
	t.now = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	t.auditor = t.newAuditor(
		slog.New(slog.DiscardHandler),
		repository.NewJSONLinesRepository[domain.TimelineEntry](),
	)
}

func (t *StateDirectoryAuditorTestSuite) newAuditor(
	logger *slog.Logger,
	timelineRepository domain.TimelineRepository,
) *StateDirectoryAuditor {
	mockProject := &compose.MockProject{}
	mockProject.On("GetStateDirectoryRoot").Return(t.stateDirectory)

	soloCtx := &context.CliContext{
		Project:         mockProject,
		Config:          &domain.Config{},
		Logger:          logger,
		CommandPath:     "start",
		CommandArgs:     []string{"start"},
		TriggerDateTime: t.now,
	}

	return NewAuditor(
		soloCtx,
		soloCtx.Logger,
		soloCtx.Project,
		repository.NewJSONFileRepository[*domain.ExecutionEvent](),
		repository.NewAppendFileStore(),
		timelineRepository,
		func() time.Time { return t.now },
	)
}

func (t *StateDirectoryAuditorTestSuite) loadTimeline() []domain.TimelineEntry {
	entries, err := repository.NewJSONLinesRepository[domain.TimelineEntry]().
		Load(filepath.Join(t.outputDirectory, "events.jsonl"))
	t.Require().NoError(err)

	return entries
}

// recordEvent publishes one event during a recorded command and returns the entry
// it produced, without the entries for the start and end of the command.
func (t *StateDirectoryAuditorTestSuite) recordEvent(event events.Event) domain.TimelineEntry {
	t.Require().NoError(t.auditor.RecordExecutionEvent("Docker", func() error {
		t.auditor.Publish(event)

		return nil
	}))

	entries := t.loadTimeline()
	t.Require().Len(entries, 3)

	return entries[1]
}

func (t *StateDirectoryAuditorTestSuite) newBaseEvent() wf.BaseWorkflowEvent {
	return wf.BaseWorkflowEvent{
		OccurredAt:        t.now,
		ServiceName:       "php",
		ContainerName:     "php-1",
		FullContainerName: "test_project-php-1",
		WorkflowName:      workflowcommon.PreExecuteContainer,
	}
}

// newWorkflowEntry returns the entry expected for an event made with newBaseEvent.
func (t *StateDirectoryAuditorTestSuite) newWorkflowEntry(kind domain.TimelineEntryKind) domain.TimelineEntry {
	return domain.TimelineEntry{
		Time:              t.now,
		Kind:              kind,
		Service:           "php",
		Container:         "php-1",
		FullContainerName: "test_project-php-1",
		Workflow:          "pre_execute_container",
	}
}

func pointerTo[T any](value T) *T {
	return &value
}

func (t *StateDirectoryAuditorTestSuite) TestRecordExecutionEvent_Succeeds() {
	startedAt := t.now
	completedAt := startedAt.Add(5 * time.Second)

	t.NoError(t.auditor.RecordExecutionEvent("Docker", func() error {
		t.now = completedAt

		return nil
	}))

	t.Equal([]domain.TimelineEntry{
		{Time: startedAt, Kind: domain.RunStartedEntry},
		{Time: completedAt, Kind: domain.RunCompletedEntry, Successful: pointerTo(true)},
	}, t.loadTimeline())
}

// The orchestrator is recorded from the start, in case the command is interrupted.
func (t *StateDirectoryAuditorTestSuite) TestRecordExecutionEvent_RecordsOrchestrator() {
	load := func() *domain.ExecutionEvent {
		event, err := repository.NewJSONFileRepository[*domain.ExecutionEvent]().
			Load(filepath.Join(t.outputDirectory, "event.json"))
		t.Require().NoError(err)
		t.Require().NotNil(event)

		return event
	}

	t.NoError(t.auditor.RecordExecutionEvent("Docker", func() error {
		event := load()
		t.Equal("Docker", event.Orchestrator)
		t.False(event.Complete)

		return nil
	}))

	event := load()
	t.Equal("Docker", event.Orchestrator)
	t.True(event.Complete)
}

func (t *StateDirectoryAuditorTestSuite) TestRecordExecutionEvent_Fails() {
	startedAt := t.now
	completedAt := startedAt.Add(5 * time.Second)
	callbackErr := errors.New("mock callback error")

	err := t.auditor.RecordExecutionEvent("Docker", func() error {
		t.now = completedAt

		return callbackErr
	})

	t.Equal(callbackErr, err)
	t.Equal([]domain.TimelineEntry{
		{Time: startedAt, Kind: domain.RunStartedEntry},
		{
			Time:       completedAt,
			Kind:       domain.RunCompletedEntry,
			Successful: pointerTo(false),
			Error:      "mock callback error",
		},
	}, t.loadTimeline())
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_WorkflowStarted() {
	entry := t.recordEvent(&wf.StartedEvent{BaseWorkflowEvent: t.newBaseEvent()})

	t.Equal(t.newWorkflowEntry(domain.WorkflowStartedEntry), entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_WorkflowCompleted() {
	entry := t.recordEvent(&wf.CompleteEvent{BaseWorkflowEvent: t.newBaseEvent(), Successful: true})

	expected := t.newWorkflowEntry(domain.WorkflowCompletedEntry)
	expected.Successful = pointerTo(true)
	t.Equal(expected, entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_WorkflowCompletedUnsuccessfully() {
	entry := t.recordEvent(&wf.CompleteEvent{BaseWorkflowEvent: t.newBaseEvent(), Successful: false})

	expected := t.newWorkflowEntry(domain.WorkflowCompletedEntry)
	expected.Successful = pointerTo(false)
	t.Equal(expected, entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_WorkflowSkippedWithSteps() {
	entry := t.recordEvent(&wf.SkippedEvent{BaseWorkflowEvent: t.newBaseEvent(), Successful: true, HasSteps: true})

	expected := t.newWorkflowEntry(domain.WorkflowSkippedEntry)
	expected.HasSteps = pointerTo(true)
	t.Equal(expected, entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_WorkflowSkippedWithoutSteps() {
	entry := t.recordEvent(&wf.SkippedEvent{BaseWorkflowEvent: t.newBaseEvent(), Successful: true, HasSteps: false})

	expected := t.newWorkflowEntry(domain.WorkflowSkippedEntry)
	expected.HasSteps = pointerTo(false)
	t.Equal(expected, entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_WorkflowTimedOut() {
	baseEvent := t.newBaseEvent()
	baseEvent.ServiceName = ""

	entry := t.recordEvent(&wf.TimedOutEvent{BaseWorkflowEvent: baseEvent})

	expected := t.newWorkflowEntry(domain.WorkflowTimedOutEntry)
	expected.Service = ""
	t.Equal(expected, entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_WorkflowConnectionLost() {
	entry := t.recordEvent(&wf.ErrorEvent{BaseWorkflowEvent: t.newBaseEvent(), Err: errors.New("mock recv error")})

	expected := t.newWorkflowEntry(domain.WorkflowConnectionLostEntry)
	expected.Error = "mock recv error"
	t.Equal(expected, entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_StepStarted() {
	entry := t.recordEvent(&wf.StepStartedEvent{
		BaseWorkflowEvent: t.newBaseEvent(),
		StepID:            "12345",
		Name:              "Install",
		Command:           "/bin/sh",
		Arguments:         []string{"-c", "composer install"},
		Cwd:               "/var/www/project",
		Shell:             "/bin/sh",
	})

	expected := t.newWorkflowEntry(domain.StepStartedEntry)
	expected.StepID = "12345"
	expected.Name = "Install"
	expected.Command = "/bin/sh"
	expected.Arguments = []string{"-c", "composer install"}
	expected.WorkingDirectory = "/var/www/project"
	t.Equal(expected, entry)
}

func (t *StateDirectoryAuditorTestSuite) assertStepCompleted(exitCode uint8) {
	entry := t.recordEvent(&wf.StepCompleteEvent{
		BaseWorkflowEvent: t.newBaseEvent(),
		StepID:            "12345",
		Command:           "/bin/sh",
		Arguments:         []string{"-c", "composer install"},
		Cwd:               "/var/www/project",
		Shell:             "/bin/sh",
		ExitCode:          exitCode,
	})

	expected := t.newWorkflowEntry(domain.StepCompletedEntry)
	expected.StepID = "12345"
	expected.ExitCode = pointerTo(exitCode)
	t.Equal(expected, entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_StepCompleted() {
	t.assertStepCompleted(0)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_StepCompletedWithNonZeroExitCode() {
	t.assertStepCompleted(3)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_StepOutputIsNotInTimeline() {
	t.Require().NoError(t.auditor.RecordExecutionEvent("Docker", func() error {
		t.auditor.Publish(&wf.StepOutputEvent{
			BaseWorkflowEvent: t.newBaseEvent(),
			StepID:            "12345",
			Stdout:            "output",
		})

		return nil
	}))

	t.Len(t.loadTimeline(), 2)

	output, err := os.ReadFile(filepath.Join(t.outputDirectory, "pre_execute_container", "12345.out"))
	t.Require().NoError(err)
	t.Equal("output", string(output))
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_LateDeliveryKeepsTimeOfEvent() {
	event := &wf.StartedEvent{BaseWorkflowEvent: t.newBaseEvent()}
	occurredAt := t.now
	t.now = t.now.Add(2 * time.Second)

	t.Equal(occurredAt, t.recordEvent(event).Time)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_EntriesCanBeReadDuringCommand() {
	var kinds []domain.TimelineEntryKind

	t.Require().NoError(t.auditor.RecordExecutionEvent("Docker", func() error {
		t.auditor.Publish(&wf.StartedEvent{BaseWorkflowEvent: t.newBaseEvent()})
		t.auditor.Publish(&wf.StepStartedEvent{BaseWorkflowEvent: t.newBaseEvent(), StepID: "12345"})

		// The step is still running, so this is what would remain if Solo were killed
		for _, entry := range t.loadTimeline() {
			kinds = append(kinds, entry.Kind)
		}

		return nil
	}))

	t.Equal([]domain.TimelineEntryKind{
		domain.RunStartedEntry,
		domain.WorkflowStartedEntry,
		domain.StepStartedEntry,
	}, kinds)
}

// assertAppendFails records a command that returns callbackErr while nothing can be
// added to the timeline.
func (t *StateDirectoryAuditorTestSuite) assertAppendFails(callbackErr error) {
	timelineRepository := &mock_repository.MockTimelineRepository{}
	timelineRepository.On("Append", mock.Anything, mock.Anything).Return(errors.New("mock append error"))

	logHandler := &logging.MockHandler{}
	logHandler.On("Enabled", gocontext.Background(), mock.Anything).Return(true)
	logHandler.On("Handle", gocontext.Background(), mock.MatchedBy(func(record slog.Record) bool {
		return record.Level == slog.LevelError && record.Message == "Failed to append timeline entry"
	})).Return(nil)

	auditor := t.newAuditor(slog.New(logHandler), timelineRepository)

	err := auditor.RecordExecutionEvent("Docker", func() error {
		auditor.Publish(&wf.StartedEvent{BaseWorkflowEvent: t.newBaseEvent()})

		return callbackErr
	})

	t.Equal(callbackErr, err)
	timelineRepository.AssertNumberOfCalls(t.T(), "Append", 3)
	logHandler.AssertNumberOfCalls(t.T(), "Handle", 3)
}

func (t *StateDirectoryAuditorTestSuite) TestRecordExecutionEvent_AppendFailsForSuccessfulCommand() {
	t.assertAppendFails(nil)
}

func (t *StateDirectoryAuditorTestSuite) TestRecordExecutionEvent_AppendFailsForFailedCommand() {
	t.assertAppendFails(errors.New("mock callback error"))
}

// publishWorkflowEvents publishes the events of a workflow that ran one step.
func (t *StateDirectoryAuditorTestSuite) publishWorkflowEvents() {
	t.auditor.Publish(&wf.StartedEvent{BaseWorkflowEvent: t.newBaseEvent()})
	t.auditor.Publish(&wf.StepStartedEvent{BaseWorkflowEvent: t.newBaseEvent(), StepID: "12345"})
	t.auditor.Publish(&wf.StepOutputEvent{BaseWorkflowEvent: t.newBaseEvent(), StepID: "12345", Stdout: "output"})
	t.auditor.Publish(&wf.StepCompleteEvent{BaseWorkflowEvent: t.newBaseEvent(), StepID: "12345"})
	t.auditor.Publish(&wf.CompleteEvent{BaseWorkflowEvent: t.newBaseEvent(), Successful: true})
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_WithoutRecordedCommandWritesNothing() {
	t.publishWorkflowEvents()

	entries, err := os.ReadDir(t.stateDirectory)
	t.Require().NoError(err)
	t.Empty(entries)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_AfterRecordedCommandWritesNothing() {
	t.Require().NoError(t.auditor.RecordExecutionEvent("Docker", func() error { return nil }))
	t.publishWorkflowEvents()

	t.Len(t.loadTimeline(), 2)
	t.NoDirExists(filepath.Join(t.outputDirectory, "pre_execute_container"))
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_OrchestratorFailed() {
	entry := t.recordEvent(&progress.OrchestratorFailedEvent{OccurredAt: t.now, Message: "mock error"})

	t.Equal(domain.TimelineEntry{Time: t.now, Kind: domain.OrchestratorFailedEntry, Error: "mock error"}, entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_ContainerActionStarted() {
	entry := t.recordEvent(&progress.ComposeProgressEvent{
		OccurredAt:        t.now,
		Action:            progress2.Create,
		EntityType:        progress2.Container,
		FullEntityName:    "test_project-php-1",
		ProjectEntityName: "php-1",
		Status:            progress2.InProgress,
	})

	t.Equal(domain.TimelineEntry{
		Time:              t.now,
		Kind:              domain.ActionStartedEntry,
		Container:         "php-1",
		FullContainerName: "test_project-php-1",
		ResourceType:      "Container",
		Action:            "Creating",
	}, entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_NetworkActionCompleted() {
	entry := t.recordEvent(&progress.ComposeProgressEvent{
		OccurredAt:        t.now,
		Action:            progress2.Remove,
		EntityType:        progress2.Network,
		FullEntityName:    "test_project_default",
		ProjectEntityName: "default",
		Status:            progress2.Complete,
	})

	t.Equal(domain.TimelineEntry{
		Time:         t.now,
		Kind:         domain.ActionCompletedEntry,
		ResourceType: "Network",
		Resource:     "default",
		Action:       "Removing",
	}, entry)
}

func (t *StateDirectoryAuditorTestSuite) TestPublish_UnnamedActionFailed() {
	entry := t.recordEvent(&progress.ComposeProgressEvent{
		OccurredAt:        t.now,
		EntityType:        progress2.Image,
		FullEntityName:    "php:1",
		ProjectEntityName: "php:1",
		Status:            progress2.Failed,
	})

	t.Equal(domain.TimelineEntry{
		Time: t.now, Kind: domain.ActionFailedEntry, ResourceType: "Image", Resource: "php:1",
	}, entry)
}
