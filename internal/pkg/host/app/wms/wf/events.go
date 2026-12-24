package wf

import (
	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
)

type BaseWorkflowEvent struct {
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
}

type ErrorEvent struct {
	BaseWorkflowEvent
	Err error
}

// ContainersAwaitedEvent is published when a lifecycle command knows which
// containers it will wait for, before any of them are asked to run a workflow.
type ContainersAwaitedEvent struct {
	FullContainerNames []string
}

// TimeoutEvent is published when a container did not complete a workflow
// before its timeout, and is no longer being waited for.
type TimeoutEvent struct {
	FullContainerName string
	WorkflowName      workflowcommon.WorkflowName
}
