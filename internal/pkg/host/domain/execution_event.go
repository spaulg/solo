package domain

import "time"

type ExecutionEvent struct {
	StartedAt   time.Time `json:"started_at"`
	CommandPath string    `json:"command_path"`
	CommandArgs []string  `json:"command_args"`
	Error       string    `json:"error"`
	Complete    bool      `json:"complete"`
}

func NewExecutionEvent(startedAt time.Time, commandPath string, commandArgs []string) *ExecutionEvent {
	return &ExecutionEvent{
		StartedAt:   startedAt,
		CommandPath: commandPath,
		CommandArgs: commandArgs,
		Complete:    false,
	}
}

func (t *ExecutionEvent) MarkComplete(res error) {
	if res != nil {
		t.Error = res.Error()
	}

	t.Complete = true
}
