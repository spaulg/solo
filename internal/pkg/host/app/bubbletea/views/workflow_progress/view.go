package workflow_progress

import (
	"log/slog"
	"sync"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/components/heading"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/models/execution_event_overview"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
	"github.com/spaulg/solo/internal/pkg/host/infra/repository"
)

const headingHeight = 1

// View runs a command and shows the progress of its workflows. It is the lower
// part of the wflogs view, for a command that is still running.
type View struct {
	soloCtx       *context.CliContext
	eventManager  events.Manager
	layoutManager *layout.Manager

	title string
	// work runs the command. Further calls wait for, and return, the same result.
	work func() error

	queue *eventQueue
	state *progressState

	runState runState
	// displayed is false until there are containers to wait for
	displayed    bool
	pauseCleanup bool
	err          error

	width  int
	height int

	heading                tea.Model
	executionEventOverview tea.Model

	keyMap KeyMap
}

func DefaultKeyMap() KeyMap {
	return KeyMap{
		Close: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "close"),
		),
		Cleanup: key.NewBinding(
			key.WithKeys("c"),
			key.WithHelp("c", "clean up"),
		),
	}
}

// WithoutCleanupPause starts cleanup as soon as it is ready, instead of waiting
// for the user's permission.
func WithoutCleanupPause() Option {
	return func(view *View) {
		view.pauseCleanup = false
	}
}

func NewView(
	soloCtx *context.CliContext,
	eventManager events.Manager,
	title string,
	work Work,
	opts ...Option,
) View {
	queue := newEventQueue()
	activeModel := layout.NewActiveModel()

	view := View{
		soloCtx:      soloCtx,
		eventManager: eventManager,
		layoutManager: layout.NewLayoutManager(
			layout.VerticalLayoutDirection,
			[]layout.Spec{
				layout.NewFixedLayoutSpec(headingHeight, lipgloss.NewStyle()),
				layout.NewFillLayoutSpec(lipgloss.NewStyle()),
			},
		),
		title: title,
		work: sync.OnceValue(func() error {
			return work(func() {
				// Whether to pause depends on earlier events, so they must
				// be queued before the request
				eventManager.Wait()
				queue.awaitCleanup()
			})
		}),
		queue:        queue,
		state:        newProgressState(soloCtx.Project.Name()),
		pauseCleanup: true,
		executionEventOverview: execution_event_overview.NewModel(
			activeModel,
			soloCtx.Project.ResolveStateDirectory("audit_logs"),
			repository.NewJSONFileRepository[domain.ContainerStepMap](),
			repository.NewJSONFileRepository[*domain.WorkflowStepLogMeta](),
			repository.NewAppendFileStore(),
			execution_event_overview.WithLive(soloCtx.ExecutionName()),
		),
		keyMap: DefaultKeyMap(),
	}

	view.heading = heading.NewComponent(view.headingText())

	for _, opt := range opts {
		opt(&view)
	}

	return view
}

// Finished reports whether the work has finished, and its result been received.
func (t View) Finished() bool {
	return t.runState == runStateFinished
}

// Err returns the error returned by the work, once finished.
func (t View) Err() error {
	return t.err
}

// FinishWithoutDisplay waits for the work to finish when the view cannot be
// shown, starting it if necessary. Cleanup does not wait for permission.
func (t View) FinishWithoutDisplay() error {
	t.queue.stop()

	return t.work()
}

func (t View) Init() tea.Cmd {
	return tea.Batch(
		t.heading.Init(),
		t.executionEventOverview.Init(),
		t.runWork,
		t.queue.next,
	)
}

// runWork is a tea.Cmd that runs the work. Its result is queued, instead of being
// returned, so that it arrives after every event.
func (t View) runWork() tea.Msg {
	t.eventManager.Subscribe(t.queue)

	err := t.work()

	t.eventManager.Wait()
	t.eventManager.Unsubscribe(t.queue)

	// Other commands can use the project while this one waits to be closed
	if unlockErr := t.soloCtx.Unlock(); unlockErr != nil {
		t.soloCtx.Logger.Warn("Failed to release project lock", slog.Any("error", unlockErr))
	}

	t.queue.send(workFinished{err: err})

	return nil
}

func (t View) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		t.width, t.height = m.Width, m.Height

		return t, tea.Batch(t.layoutManager.ResizeComponents(
			t.width,
			t.height,
			&t.heading,
			&t.executionEventOverview,
		)...)

	case queuedEvents:
		cmd := t.handleEvents(m)

		return t, cmd

	case tea.KeyMsg:
		cmd := t.handleKey(m)

		return t, cmd
	}

	cmd := t.forward(msg)

	return t, cmd
}

func (t *View) handleEvents(queued queuedEvents) tea.Cmd {
	var cmds []tea.Cmd
	var msgs []tea.Msg

	// The panes are updated here, instead of returning the messages as commands,
	// because a batch of commands does not keep its order
	showChanges := func() {
		for _, msg := range msgs {
			cmds = append(cmds, t.forward(msg))
		}

		msgs = nil
	}

	for _, event := range queued {
		switch e := event.(type) {
		case cleanupRequested:
			showChanges()
			cmds = append(cmds, t.requestCleanup())

		case workFinished:
			showChanges()
			cmds = append(cmds, t.finish(e.err))

		default:
			for _, msg := range t.state.apply(event) {
				msgs = appendMessage(msgs, msg)
			}

			t.displayed = t.displayed || t.state.hasContainers()
		}
	}

	showChanges()

	if !t.Finished() {
		cmds = append(cmds, t.queue.next)
	}

	return tea.Batch(cmds...)
}

// appendMessage appends a message, joining a step's output to the output before
// it when no other kind of message is in between.
func appendMessage(msgs []tea.Msg, msg tea.Msg) []tea.Msg {
	output, ok := msg.(messages.WorkflowStepOutput)
	if !ok {
		return append(msgs, msg)
	}

	for i := len(msgs) - 1; i >= 0; i-- {
		previous, ok := msgs[i].(messages.WorkflowStepOutput)
		if !ok {
			break
		}

		if previous.StepID == output.StepID {
			previous.Output += output.Output
			msgs[i] = previous

			return msgs
		}
	}

	return append(msgs, msg)
}

func (t *View) requestCleanup() tea.Cmd {
	if t.displayed && t.pauseCleanup {
		return t.setRunState(runStateAwaitingCleanup)
	}

	return t.startCleanup()
}

func (t *View) startCleanup() tea.Cmd {
	return tea.Batch(t.setRunState(runStateCleaning), func() tea.Msg {
		t.queue.permitCleanup()

		return nil
	})
}

// finish shows the result, unless there is nothing left to look at.
func (t *View) finish(err error) tea.Cmd {
	t.err = err
	closing := !t.displayed || t.runState == runStateCleaning
	cmd := t.setRunState(runStateFinished)

	if closing {
		return tea.Quit
	}

	return cmd
}

func (t *View) handleKey(msg tea.KeyMsg) tea.Cmd {
	switch {
	case key.Matches(msg, t.keyMap.Close):
		if t.Finished() {
			return tea.Quit
		}

		return tea.Interrupt

	case t.runState == runStateCleaning:
		// Nothing is left to navigate
		return nil

	case t.runState == runStateAwaitingCleanup && key.Matches(msg, t.keyMap.Cleanup):
		return t.startCleanup()
	}

	return t.forward(msg)
}

func (t *View) forward(msg tea.Msg) tea.Cmd {
	var headingCmd, overviewCmd tea.Cmd

	t.heading, headingCmd = t.heading.Update(msg)
	t.executionEventOverview, overviewCmd = t.executionEventOverview.Update(msg)

	return tea.Batch(headingCmd, overviewCmd)
}

func (t *View) setRunState(state runState) tea.Cmd {
	t.runState = state

	return t.forward(messages.HeadingChanged{Text: t.headingText()})
}

func (t View) headingText() string {
	switch t.runState {
	case runStateAwaitingCleanup:
		return t.title + ": waiting to clean up — c to clean up, Ctrl+C to cancel"
	case runStateCleaning:
		return t.title + ": cleaning up"
	case runStateFinished:
		return t.title + ": " + t.result() + " — Ctrl+C to close"
	default:
		return t.title + ": running — Ctrl+C to cancel"
	}
}

// result describes how the work ended.
func (t View) result() string {
	switch {
	case !t.Finished():
		return "interrupted"
	case t.err != nil:
		return "failed"
	case t.state.hasWarnings():
		return "succeeded with warnings"
	default:
		return "succeeded"
	}
}

func (t View) View() tea.View {
	// Do not show an empty display when there is nothing to wait for
	if !t.displayed {
		return tea.NewView("")
	}

	body := t.executionEventOverview.View().Content
	if t.runState == runStateCleaning {
		body = lipgloss.NewStyle().
			Width(t.width).
			Height(max(0, t.height-headingHeight)).
			Align(lipgloss.Center, lipgloss.Center).
			Render("Cleaning up…")
	}

	v := tea.NewView(t.layoutManager.Render(t.heading.View().Content, body))
	v.AltScreen = true

	return v
}
