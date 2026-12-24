package workflow_progress

import (
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/spaulg/solo/internal/pkg/host/domain/events"
)

const eventQueueSize = 256

// eventQueue passes events from the running work to the view, in order.
type eventQueue struct {
	events chan any

	stopped  chan struct{}
	stopOnce sync.Once

	cleanupPermitted chan struct{}
	permitOnce       sync.Once
}

func newEventQueue() *eventQueue {
	return &eventQueue{
		events:           make(chan any, eventQueueSize),
		stopped:          make(chan struct{}),
		cleanupPermitted: make(chan struct{}),
	}
}

// Publish receives events from the event manager.
func (t *eventQueue) Publish(event events.Event) {
	t.send(event)
}

func (t *eventQueue) send(event any) {
	select {
	case t.events <- event:
	case <-t.stopped:
	}
}

// next is a tea.Cmd that waits for an event, then returns it with any others
// that are ready, so that a burst of events is handled as one update.
func (t *eventQueue) next() tea.Msg {
	var queued queuedEvents

	select {
	case event := <-t.events:
		queued = append(queued, event)
	case <-t.stopped:
		return nil
	}

	for len(queued) < eventQueueSize {
		select {
		case event := <-t.events:
			queued = append(queued, event)
		default:
			return queued
		}
	}

	return queued
}

// awaitCleanup waits for permission to delete recorded output.
func (t *eventQueue) awaitCleanup() {
	t.send(cleanupRequested{})

	select {
	case <-t.cleanupPermitted:
	case <-t.stopped:
	}
}

func (t *eventQueue) permitCleanup() {
	t.permitOnce.Do(func() {
		close(t.cleanupPermitted)
	})
}

// stop discards events from now on, so that nothing waits for a view that is no
// longer running.
func (t *eventQueue) stop() {
	t.stopOnce.Do(func() {
		close(t.stopped)
	})
}
