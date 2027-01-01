package wf

import (
	progress2 "github.com/spaulg/solo/internal/pkg/common/domain/container/progress"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
	"github.com/spaulg/solo/internal/pkg/host/infra/container/progress"
)

// NewTimelineEntry returns the entry that records an event, or false if the event
// is not part of the timeline.
func NewTimelineEntry(event events.Event) (domain.TimelineEntry, bool) {
	switch e := event.(type) {
	case *StartedEvent:
		return newWorkflowEntry(domain.WorkflowStartedEntry, e.BaseWorkflowEvent), true

	case *CompleteEvent:
		entry := newWorkflowEntry(domain.WorkflowCompletedEntry, e.BaseWorkflowEvent)
		entry.Successful = &e.Successful

		return entry, true

	case *SkippedEvent:
		entry := newWorkflowEntry(domain.WorkflowSkippedEntry, e.BaseWorkflowEvent)
		entry.HasSteps = &e.HasSteps

		return entry, true

	case *TimedOutEvent:
		return newWorkflowEntry(domain.WorkflowTimedOutEntry, e.BaseWorkflowEvent), true

	case *ErrorEvent:
		entry := newWorkflowEntry(domain.WorkflowConnectionLostEntry, e.BaseWorkflowEvent)
		entry.Error = e.Err.Error()

		return entry, true

	case *StepStartedEvent:
		entry := newWorkflowEntry(domain.StepStartedEntry, e.BaseWorkflowEvent)
		entry.StepID = e.StepID
		entry.Name = e.Name
		entry.Command = e.Command
		entry.Arguments = e.Arguments
		entry.WorkingDirectory = e.Cwd

		return entry, true

	case *StepCompleteEvent:
		entry := newWorkflowEntry(domain.StepCompletedEntry, e.BaseWorkflowEvent)
		entry.StepID = e.StepID
		entry.ExitCode = &e.ExitCode

		return entry, true

	default:
		return newOrchestratorEntry(event)
	}
}

// newOrchestratorEntry returns the entry that records an event from the orchestrator.
func newOrchestratorEntry(event events.Event) (domain.TimelineEntry, bool) {
	switch e := event.(type) {
	case *progress.OrchestratorFailedEvent:
		return domain.TimelineEntry{
			Time:  e.OccurredAt,
			Kind:  domain.OrchestratorFailedEntry,
			Error: e.Message,
		}, true

	case *progress.ComposeProgressEvent:
		return newActionEntry(e)

	default:
		return domain.TimelineEntry{}, false
	}
}

func newActionEntry(event *progress.ComposeProgressEvent) (domain.TimelineEntry, bool) {
	entry := domain.TimelineEntry{
		Time:         event.OccurredAt,
		ResourceType: event.EntityType.String(),
	}

	switch event.Status {
	case progress2.InProgress:
		entry.Kind = domain.ActionStartedEntry
	case progress2.Complete:
		entry.Kind = domain.ActionCompletedEntry
	case progress2.Failed:
		entry.Kind = domain.ActionFailedEntry
	default:
		return domain.TimelineEntry{}, false
	}

	if event.Action != progress2.Unknown {
		entry.Action = event.Action.String()
	}

	if event.EntityType == progress2.Container {
		entry.Container = event.ProjectEntityName
		entry.FullContainerName = event.FullEntityName
	} else {
		entry.Resource = event.ProjectEntityName
	}

	return entry, true
}

func newWorkflowEntry(
	kind domain.TimelineEntryKind,
	event BaseWorkflowEvent,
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
