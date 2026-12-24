package messages

// WorkflowContainerState is the state of a container's run of a workflow.
type WorkflowContainerState int

const (
	// WorkflowContainerUnknown is used where only finished runs are shown, as in wflogs.
	WorkflowContainerUnknown WorkflowContainerState = iota
	WorkflowContainerRunning
	WorkflowContainerSucceeded
	WorkflowContainerFailed
	// WorkflowContainerWarning is a failure that did not stop the command.
	WorkflowContainerWarning
)

// WorkflowContainerUpdated adds a container's run of a workflow, or changes its state.
type WorkflowContainerUpdated struct {
	WorkflowName  string
	ContainerName string
	State         WorkflowContainerState
	Detail        string
}

// WorkflowStepUpdated is sent when a step starts, and again when it completes.
type WorkflowStepUpdated struct {
	WorkflowName     string
	ContainerName    string
	StepID           string
	Command          string
	Arguments        []string
	WorkingDirectory string
	// ExitCode is nil while the step is running
	ExitCode *uint8
}

// WorkflowStepOutput carries output from a running step.
type WorkflowStepOutput struct {
	WorkflowName  string
	ContainerName string
	StepID        string
	// Offset is the position of Output, in bytes, within the step's recorded output
	Offset int64
	Output string
}

// WaitingContainersChanged replaces the containers that have not yet reported in.
type WaitingContainersChanged struct {
	ContainerNames []string
}
