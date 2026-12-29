package workflow_progress

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/components/heading"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/models/execution_event_overview"
	"github.com/spaulg/solo/internal/pkg/host/domain"
)

// View shows the progress of a command while it runs.
type View struct {
	command func() error
	clock   func() time.Time

	// err is the error of the command, set once it has ended
	ended bool
	err   error

	layoutManager *layout.Manager

	heading                tea.Model
	executionEventOverview tea.Model
}

func NewView(orchestratorName string, command func() error, clock func() time.Time) View {
	return View{
		command: command,
		clock:   clock,
		layoutManager: layout.NewLayoutManager(
			layout.VerticalLayoutDirection,
			[]layout.Spec{
				layout.NewFixedLayoutSpec(1, lipgloss.NewStyle()),
				layout.NewFillLayoutSpec(lipgloss.NewStyle()),
			},
		),
		heading: heading.NewComponent("Workflow Progress"),
		// Nothing is read from files, because the content comes from messages
		executionEventOverview: execution_event_overview.NewModel(
			layout.NewActiveModel(),
			"",
			nil,
			nil,
			execution_event_overview.WithLiveUpdates(orchestratorName),
		),
	}
}

// Init runs the command. The start of the command is sent first, because the times of
// its events are measured from it.
func (t View) Init() tea.Cmd {
	return tea.Batch(
		t.heading.Init(),
		t.executionEventOverview.Init(),
		tea.Sequence(t.sendStart, t.runCommand),
	)
}

func (t View) sendStart() tea.Msg {
	return messages.TimelineEntryReceived{
		Entry: domain.TimelineEntry{
			Time: t.clock(),
			Kind: domain.RunStartedEntry,
		},
	}
}

func (t View) runCommand() tea.Msg {
	return messages.ExecutionEventEnded{Err: t.command()}
}

func (t View) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		cmds = t.layoutManager.ResizeComponents(
			m.Width,
			m.Height,
			&t.heading,
			&t.executionEventOverview,
		)

	default:
		if m, ok := msg.(tea.KeyMsg); ok && m.String() == "ctrl+c" {
			if t.ended {
				return t, tea.Quit
			}

			return t, tea.Interrupt
		}

		if m, ok := msg.(messages.ExecutionEventEnded); ok {
			t.ended = true
			t.err = m.Err
		}

		// Forward message
		for _, model := range []*tea.Model{
			&t.heading,
			&t.executionEventOverview,
		} {
			*model, cmd = (*model).Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	return t, tea.Batch(cmds...)
}

func (t View) View() tea.View {
	v := tea.NewView(t.layoutManager.Render(
		t.heading.View().Content,
		t.executionEventOverview.View().Content,
	))

	v.AltScreen = true

	return v
}

// Err returns the error of the command once it has ended, or nil if it succeeded.
func (t View) Err() error {
	return t.err
}
