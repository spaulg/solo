package messages

// ExecutionEventHighlighted reports the recorded command highlighted in the history.
// OrchestratorName is empty if it was not recorded.
type ExecutionEventHighlighted struct {
	ExecutionEvent   string
	OrchestratorName string
}

type ExecutionEventSelected struct {
	ExecutionEvent string
}

type ExecutionEventDeselected struct{}
