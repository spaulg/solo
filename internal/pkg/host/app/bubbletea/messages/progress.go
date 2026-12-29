package messages

import (
	"github.com/spaulg/solo/internal/pkg/host/domain"
)

// TimelineEntryReceived carries an entry of the timeline of the running command.
type TimelineEntryReceived struct {
	Entry domain.TimelineEntry
}

// StepOutputReceived carries output of a step of the running command. A step can produce
// any number of these.
type StepOutputReceived struct {
	FullContainerName string
	StepID            string
	Output            string
}

// ExecutionEventEnded reports that the running command has ended. Err is its error, or
// nil if it succeeded. Every message about the command has been sent before it.
type ExecutionEventEnded struct {
	Err error
}
