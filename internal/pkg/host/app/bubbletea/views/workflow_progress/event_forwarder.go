package workflow_progress

import (
	tea "charm.land/bubbletea/v2"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
)

// EventForwarder sends the events of the running command to the display, as messages.
type EventForwarder struct {
	send func(msg tea.Msg)
}

func NewEventForwarder(send func(msg tea.Msg)) *EventForwarder {
	return &EventForwarder{send: send}
}

func (t *EventForwarder) Publish(event events.Event) {
	if e, ok := event.(*wf.StepOutputEvent); ok {
		// In the order in which the auditor combines them
		t.send(messages.StepOutputReceived{
			FullContainerName: e.FullContainerName,
			StepID:            e.StepID,
			Output:            e.Stderr + e.Stdout,
		})
	}

	if entry, ok := wf.NewTimelineEntry(event); ok {
		t.send(messages.TimelineEntryReceived{Entry: entry})
	}
}
