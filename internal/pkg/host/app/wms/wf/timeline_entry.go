package wf

import (
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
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
		return domain.TimelineEntry{}, false
	}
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
