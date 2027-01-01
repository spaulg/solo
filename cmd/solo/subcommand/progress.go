package subcommand

import (
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/subscribers"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/views/workflow_progress"
	"github.com/spaulg/solo/internal/pkg/host/app/event_manager"
	"github.com/spaulg/solo/internal/pkg/host/infra/terminal"
)

// showProgress runs a command while showing its progress. It returns the command's error
// once the user has closed the display.
func showProgress(orchestratorName string, command func() error) error {
	p := tea.NewProgram(workflow_progress.NewView(orchestratorName, command, time.Now))

	// The display starts the command, so it receives every event
	event_manager.GetEventManagerInstance().Subscribe(subscribers.NewEventForwarder(p.Send))

	model, err := p.Run()

	if errors.Is(err, tea.ErrInterrupted) {
		if err := terminal.InterruptProcessGroup(); err != nil {
			return fmt.Errorf("failed to interrupt command: %w", err)
		}

		return errors.New("interrupted")
	}

	if err != nil {
		return err
	}

	return model.(workflow_progress.View).Err()
}
