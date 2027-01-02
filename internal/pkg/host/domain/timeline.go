package domain

import (
	"time"
)

type ContainerStatus string

const (
	ContainerSucceeded  ContainerStatus = "succeeded"
	ContainerFailed     ContainerStatus = "failed"
	ContainerIncomplete ContainerStatus = "incomplete"
)

type WorkflowStatus string

const (
	WorkflowSucceeded  WorkflowStatus = "succeeded"
	WorkflowFailed     WorkflowStatus = "failed"
	WorkflowSkipped    WorkflowStatus = "skipped"
	WorkflowTimedOut   WorkflowStatus = "timed out"
	WorkflowIncomplete WorkflowStatus = "incomplete"
)

// Timeline is what happened during a recorded command, by container. It holds only
// what is shown: containers and workflows with nothing to show are left out.
type Timeline struct {
	Containers []ContainerTimeline
}

type ContainerTimeline struct {
	Name      string
	FullName  string
	Status    ContainerStatus
	Workflows []WorkflowTimeline
}

// WorkflowTimeline is one occurrence of a workflow in a container. Offset is the time
// from the start of the command until the workflow started or, if it never started,
// until it was skipped or timed out.
type WorkflowTimeline struct {
	Name   string
	Status WorkflowStatus
	Offset time.Duration
	Steps  []StepTimeline
}

// StepTimeline is a step that started. ExitCode and Duration apply only if Finished.
type StepTimeline struct {
	ID               string
	Name             string
	Command          string
	Arguments        []string
	WorkingDirectory string
	Offset           time.Duration
	Finished         bool
	ExitCode         uint8
	Duration         time.Duration
}

// NewTimeline interprets the entries recorded for a command, in recorded order. Offsets
// are measured from startedAt, which is zero if it is not known when the command started.
func NewTimeline(startedAt time.Time, entries []TimelineEntry) *Timeline {
	builder := newTimelineBuilder(startedAt, entries)
	for _, entry := range entries {
		builder.add(entry)
	}

	return builder.build()
}
