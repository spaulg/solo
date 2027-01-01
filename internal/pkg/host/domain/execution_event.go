package domain

// ExecutionEvent is the record of a command. Orchestrator is the name to show for the
// orchestrator, or empty if none was found.
type ExecutionEvent struct {
	CommandPath  string   `json:"command_path"`
	CommandArgs  []string `json:"command_args"`
	Orchestrator string   `json:"orchestrator"`
	Error        string   `json:"error"`
	Complete     bool     `json:"complete"`
}

func NewExecutionEvent(commandPath string, commandArgs []string, orchestrator string) *ExecutionEvent {
	return &ExecutionEvent{
		CommandPath:  commandPath,
		CommandArgs:  commandArgs,
		Orchestrator: orchestrator,
		Complete:     false,
	}
}

func (t *ExecutionEvent) MarkComplete(res error) {
	if res != nil {
		t.Error = res.Error()
	}

	t.Complete = true
}
