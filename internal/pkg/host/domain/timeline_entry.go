package domain

import (
	"time"
)

type TimelineEntryKind string

const (
	RunStartedEntry             TimelineEntryKind = "run_started"
	RunCompletedEntry           TimelineEntryKind = "run_completed"
	WorkflowStartedEntry        TimelineEntryKind = "workflow_started"
	WorkflowCompletedEntry      TimelineEntryKind = "workflow_completed"
	WorkflowSkippedEntry        TimelineEntryKind = "workflow_skipped"
	WorkflowTimedOutEntry       TimelineEntryKind = "workflow_timed_out"
	WorkflowConnectionLostEntry TimelineEntryKind = "workflow_connection_lost"
	StepStartedEntry            TimelineEntryKind = "step_started"
	StepCompletedEntry          TimelineEntryKind = "step_completed"
)

// TimelineEntry is one event in the timeline of a recorded command. HasSteps,
// ExitCode and Successful are nil when they do not apply to the kind of entry.
type TimelineEntry struct {
	Time              time.Time         `json:"time"`
	Kind              TimelineEntryKind `json:"kind"`
	Service           string            `json:"service,omitempty"`
	Container         string            `json:"container,omitempty"`
	FullContainerName string            `json:"full_container_name,omitempty"`
	Workflow          string            `json:"workflow,omitempty"`
	HasSteps          *bool             `json:"has_steps,omitempty"`
	StepID            string            `json:"step_id,omitempty"`
	Name              string            `json:"name,omitempty"`
	Command           string            `json:"command,omitempty"`
	Arguments         []string          `json:"arguments,omitempty"`
	WorkingDirectory  string            `json:"working_directory,omitempty"`
	ExitCode          *uint8            `json:"exit_code,omitempty"`
	Successful        *bool             `json:"successful,omitempty"`
	Error             string            `json:"error,omitempty"`
}
