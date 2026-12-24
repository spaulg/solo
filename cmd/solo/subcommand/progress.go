package subcommand

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/views/workflow_progress"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/app/event_manager"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
	"github.com/spaulg/solo/internal/pkg/host/infra/terminal"
)

var errInterrupted = errors.New("interrupted")

// progressDisplay holds what is needed to show progress in a terminal.
type progressDisplay struct {
	eventManager   events.Manager
	isInteractive  func() bool
	interrupt      func() error
	holdLogOutput  func() (release func())
	output         io.Writer
	programOptions []tea.ProgramOption
}

// showProgress runs a command, showing the progress of its workflows if the input
// and output are a terminal. The command's error is returned unchanged.
func showProgress(
	soloCtx *context.CliContext,
	title string,
	work workflow_progress.Work,
	options ...workflow_progress.Option,
) error {
	display := progressDisplay{
		eventManager:  event_manager.GetEventManagerInstance(),
		isInteractive: func() bool { return terminal.IsInteractive(os.Stdin, os.Stdout) },
		interrupt:     terminal.InterruptProcessGroup,
		holdLogOutput: terminal.HoldLogOutput,
		output:        os.Stdout,
	}

	return display.run(soloCtx, title, work, options...)
}

func (t progressDisplay) run(
	soloCtx *context.CliContext,
	title string,
	work workflow_progress.Work,
	options ...workflow_progress.Option,
) error {
	if !t.isInteractive() {
		return work(func() {})
	}

	view := workflow_progress.NewView(soloCtx, t.eventManager, title, work, options...)

	releaseLogOutput := t.holdLogOutput()
	model, err := tea.NewProgram(view, t.programOptions...).Run()
	releaseLogOutput()

	if finalView, ok := model.(workflow_progress.View); ok {
		view = finalView
	}

	if !view.Finished() && err != nil && !errors.Is(err, tea.ErrInterrupted) {
		soloCtx.Logger.Warn("Progress display failed, continuing without it", slog.Any("error", err))

		return view.FinishWithoutDisplay()
	}

	if summary := view.Summary(); summary != "" {
		_, _ = fmt.Fprint(t.output, summary)
	}

	if view.Finished() {
		return view.Err()
	}

	// The work is still running. This normally ends the process.
	if err := t.interrupt(); err != nil {
		return err
	}

	return errInterrupted
}
