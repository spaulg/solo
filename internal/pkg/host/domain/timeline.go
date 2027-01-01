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

type ActionStatus string

const (
	ActionInProgress ActionStatus = "in progress"
	ActionDone       ActionStatus = "done"
	ActionFailed     ActionStatus = "failed"
)

// Timeline is what happened during a recorded command, by container. It holds only
// what is shown: containers and workflows with nothing to show are left out.
type Timeline struct {
	Orchestrator OrchestratorTimeline
	Containers   []ContainerTimeline
}

// OrchestratorTimeline is what the orchestrator did that does not belong to one container.
// Status is empty if there are no actions or errors.
type OrchestratorTimeline struct {
	Status  ContainerStatus
	Actions []ActionTimeline
	Errors  []string
}

// OrchestratorTitle returns the title to show for an orchestrator, such as
// "Orchestrator (Docker)". The name is empty if it is not known.
func OrchestratorTitle(name string) string {
	if name == "" {
		return "Orchestrator"
	}

	return "Orchestrator (" + name + ")"
}

type ContainerTimeline struct {
	Name      string
	FullName  string
	Status    ContainerStatus
	Workflows []WorkflowTimeline
	Actions   []ActionTimeline
}

// ActionTimeline is something the orchestrator did to a resource. Resource is empty if it
// is the container that the timeline is of. Offset is the time from the start of the
// command until the action began.
type ActionTimeline struct {
	ResourceType string
	Resource     string
	Action       string
	Status       ActionStatus
	Offset       time.Duration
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

// NewTimeline interprets the entries recorded for a command, in recorded order.
func NewTimeline(entries []TimelineEntry) *Timeline {
	builder := newTimelineBuilder(entries)
	for _, entry := range entries {
		builder.add(entry)
	}

	return builder.build()
}
