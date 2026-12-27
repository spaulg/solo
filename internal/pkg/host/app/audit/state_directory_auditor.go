package audit

import (
	"fmt"
	"log/slog"
	"path"
	"sync"
	"time"

	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
)

const auditLogsPath = "audit_logs"
const executionEventFile = "event.json"
const timelineFile = "events.jsonl"

type StateDirectoryAuditor struct {
	soloCtx *context.CliContext
	logger  *slog.Logger

	// mu guards recording and all writing during a recorded command
	mu        sync.Mutex
	recording bool

	outputDirectory          string
	executionEventRepository domain.ExecutionEventRepository
	logWriter                domain.LogWriter
	timelineRepository       domain.TimelineRepository
	clock                    func() time.Time
}

func NewAuditor(
	soloCtx *context.CliContext,
	logger *slog.Logger,
	project domain.Project,
	executionEventRepository domain.ExecutionEventRepository,
	logWriter domain.LogWriter,
	timelineRepository domain.TimelineRepository,
	clock func() time.Time,
) *StateDirectoryAuditor {
	outputDirectory := path.Join(
		project.GetStateDirectoryRoot(),
		auditLogsPath,
		soloCtx.TriggerDateTime.Format("2006-01-02T15-04-05.999999999Z"),
	)

	return &StateDirectoryAuditor{
		soloCtx:                  soloCtx,
		logger:                   logger,
		outputDirectory:          outputDirectory,
		executionEventRepository: executionEventRepository,
		logWriter:                logWriter,
		timelineRepository:       timelineRepository,
		clock:                    clock,
	}
}

func (t *StateDirectoryAuditor) RecordExecutionEvent(callback func() error) error {
	eventFile := path.Join(t.outputDirectory, executionEventFile)

	workflowEvent := domain.NewExecutionEvent(t.soloCtx.CommandPath, t.soloCtx.CommandArgs)
	if err := t.executionEventRepository.Save(eventFile, workflowEvent); err != nil {
		return fmt.Errorf("failed to record workflow event start: %w", err)
	}

	t.startRecording()

	res := callback()
	workflowEvent.MarkComplete(res)

	t.stopRecording(res)

	if err := t.executionEventRepository.Save(eventFile, workflowEvent); err != nil {
		return fmt.Errorf("failed to record workflow event complete: %w", err)
	}

	return res
}

func (t *StateDirectoryAuditor) startRecording() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.recording = true
	t.appendTimelineEntry(domain.TimelineEntry{
		Time: t.clock(),
		Kind: domain.RunStartedEntry,
	})
}

func (t *StateDirectoryAuditor) stopRecording(res error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.appendTimelineEntry(t.newRunCompletedEntry(t.clock(), res))
	t.recording = false
}

// Publish records an event. Events outside RecordExecutionEvent are ignored, because
// they belong to a command that is not recorded, such as clean.
func (t *StateDirectoryAuditor) Publish(event events.Event) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.recording {
		return
	}

	if e, ok := event.(*wf.StepOutputEvent); ok {
		t.writeStepOutput(e)
	}

	if entry, ok := t.newTimelineEntry(event); ok {
		t.appendTimelineEntry(entry)
	}
}

// appendTimelineEntry logs a failure instead of returning it, because it must
// not affect the command being recorded.
func (t *StateDirectoryAuditor) appendTimelineEntry(entry domain.TimelineEntry) {
	filePath := path.Join(t.outputDirectory, timelineFile)
	if err := t.timelineRepository.Append(filePath, entry); err != nil {
		t.logger.Error("Failed to append timeline entry", slog.String("path", filePath), slog.String("kind", string(entry.Kind)), slog.Any("error", err))
	}
}

func (t *StateDirectoryAuditor) writeStepOutput(e *wf.StepOutputEvent) {
	if e.Stderr == "" && e.Stdout == "" {
		return
	}

	outputDirectory := path.Join(
		t.outputDirectory,
		e.WorkflowName.String(),
	)

	// Combined file
	combinedOutputPath := path.Join(outputDirectory, e.StepID+".out")
	if err := t.logWriter.Append(combinedOutputPath, []byte(e.Stderr)); err != nil {
		t.logger.Error("Failed to write step output to log file", slog.String("path", combinedOutputPath), slog.Any("error", err))
	}

	if err := t.logWriter.Append(combinedOutputPath, []byte(e.Stdout)); err != nil {
		t.logger.Error("Failed to write step output to log file", slog.String("path", combinedOutputPath), slog.Any("error", err))
	}

	// stderr file
	stderrPath := path.Join(outputDirectory, e.StepID+".stderr")
	if err := t.logWriter.Append(stderrPath, []byte(e.Stderr)); err != nil {
		t.logger.Error("Failed to write step output to log file", slog.String("path", stderrPath), slog.Any("error", err))
	}

	// stdout file
	stdoutPath := path.Join(outputDirectory, e.StepID+".stdout")
	if err := t.logWriter.Append(stdoutPath, []byte(e.Stdout)); err != nil {
		t.logger.Error("Failed to write step output to log file", slog.String("path", stdoutPath), slog.Any("error", err))
	}
}

func (t *StateDirectoryAuditor) newRunCompletedEntry(completedAt time.Time, err error) domain.TimelineEntry {
	successful := err == nil
	entry := domain.TimelineEntry{
		Time:       completedAt,
		Kind:       domain.RunCompletedEntry,
		Successful: &successful,
	}

	if err != nil {
		entry.Error = err.Error()
	}

	return entry
}

// newTimelineEntry returns the entry that records an event, or false if the event
// is not part of the timeline.
func (t *StateDirectoryAuditor) newTimelineEntry(event events.Event) (domain.TimelineEntry, bool) {
	switch e := event.(type) {
	case *wf.StartedEvent:
		return t.newWorkflowEntry(domain.WorkflowStartedEntry, e.BaseWorkflowEvent), true

	case *wf.CompleteEvent:
		entry := t.newWorkflowEntry(domain.WorkflowCompletedEntry, e.BaseWorkflowEvent)
		entry.Successful = &e.Successful

		return entry, true

	case *wf.SkippedEvent:
		entry := t.newWorkflowEntry(domain.WorkflowSkippedEntry, e.BaseWorkflowEvent)
		entry.HasSteps = &e.HasSteps

		return entry, true

	case *wf.TimedOutEvent:
		return t.newWorkflowEntry(domain.WorkflowTimedOutEntry, e.BaseWorkflowEvent), true

	case *wf.ErrorEvent:
		entry := t.newWorkflowEntry(domain.WorkflowConnectionLostEntry, e.BaseWorkflowEvent)
		entry.Error = e.Err.Error()

		return entry, true

	case *wf.StepStartedEvent:
		entry := t.newWorkflowEntry(domain.StepStartedEntry, e.BaseWorkflowEvent)
		entry.StepID = e.StepID
		entry.Name = e.Name
		entry.Command = e.Command
		entry.Arguments = e.Arguments
		entry.WorkingDirectory = e.Cwd

		return entry, true

	case *wf.StepCompleteEvent:
		entry := t.newWorkflowEntry(domain.StepCompletedEntry, e.BaseWorkflowEvent)
		entry.StepID = e.StepID
		entry.ExitCode = &e.ExitCode

		return entry, true

	default:
		return domain.TimelineEntry{}, false
	}
}

func (t *StateDirectoryAuditor) newWorkflowEntry(
	kind domain.TimelineEntryKind,
	event wf.BaseWorkflowEvent,
) domain.TimelineEntry {
	return domain.TimelineEntry{
		Time:              event.OccurredAt,
		Kind:              kind,
		Service:           event.ServiceName,
		Container:         event.ContainerName,
		FullContainerName: event.FullContainerName,
		Workflow:          event.WorkflowName.String(),
	}
}
