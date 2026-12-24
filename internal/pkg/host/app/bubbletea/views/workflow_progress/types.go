package workflow_progress

import (
	"charm.land/bubbles/v2/key"
)

// Work is the command whose progress is shown. A command that deletes recorded
// output must first call awaitCleanup, which returns once it may do so.
type Work func(awaitCleanup func()) error

type Option func(view *View)

type KeyMap struct {
	Close   key.Binding
	Cleanup key.Binding
}

type runState int

const (
	runStateWorking runState = iota
	runStateAwaitingCleanup
	runStateCleaning
	runStateFinished
)

// cleanupRequested is queued when the work is ready to delete recorded output.
type cleanupRequested struct{}

// workFinished is queued when the work has returned.
type workFinished struct {
	err error
}

// queuedEvents carries events taken from the queue, in order.
type queuedEvents []any
