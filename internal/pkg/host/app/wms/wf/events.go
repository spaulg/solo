package wf

import (
	"time"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
)

type BaseWorkflowEvent struct {
	// OccurredAt is when the event happened. Delivery is asynchronous, so a
	// subscriber can receive the event later than this.
	OccurredAt        time.Time
	ServiceName       string
	ContainerName     string
	FullContainerName string
	WorkflowName      workflowcommon.WorkflowName
}

type StartedEvent struct {
	BaseWorkflowEvent
}

type StepStartedEvent struct {
	BaseWorkflowEvent
	StepID    string
	Name      string
	Command   string
	Arguments []string
	Cwd       string
	Shell     string
}

type StepOutputEvent struct {
	BaseWorkflowEvent
	StepID string
	Stdout string
	Stderr string
}

type StepCompleteEvent struct {
	BaseWorkflowEvent
	StepID    string
	Command   string
	Arguments []string
	Cwd       string
	Shell     string
	ExitCode  uint8
}

type CompleteEvent struct {
	BaseWorkflowEvent
	Successful bool
}

type SkippedEvent struct {
	BaseWorkflowEvent
	Successful bool
	// HasSteps is whether the service defines steps for the workflow.
	HasSteps bool
}

// TimedOutEvent reports that Solo stopped waiting for a workflow. The container
// may never have started the workflow, and may still be running it.
type TimedOutEvent struct {
	BaseWorkflowEvent
}

type ErrorEvent struct {
	BaseWorkflowEvent
	Err error
}
