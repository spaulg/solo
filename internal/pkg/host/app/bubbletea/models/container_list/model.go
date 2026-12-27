package container_list

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/domain"
)

const timelineFile = "events.jsonl"

type Model struct {
	activeModel *layout.ActiveModel

	modelID string
	width   int
	height  int

	auditLogsPath      string
	timelineRepository domain.TimelineRepository

	executionEventName string
	containers         []domain.ContainerTimeline
	loaded             bool
	err                error

	// entered is set from when a command is selected until it is left again. Containers
	// load asynchronously, so it tells handleLoaded whether to select the first one
	entered       bool
	selectedIndex int

	// scrollOffset is the number of lines hidden above the top of the pane
	scrollOffset int

	keyMap KeyMap
	styles Styles
}

func DefaultStyles() Styles {
	return Styles{
		Selected:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212")),
		Succeeded:  lipgloss.NewStyle().Foreground(lipgloss.Color("42")),
		Failed:     lipgloss.NewStyle().Foreground(lipgloss.Color("196")),
		Incomplete: lipgloss.NewStyle().Foreground(lipgloss.Color("214")),
		Error:      lipgloss.NewStyle().Foreground(lipgloss.Color("196")),
	}
}

func DefaultKeyMap() KeyMap {
	return KeyMap{
		LineUp: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		LineDown: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Escape: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "back"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "view timeline"),
		),
	}
}

func NewModel(
	activeModel *layout.ActiveModel,
	auditLogsPath string,
	timelineRepository domain.TimelineRepository,
) Model {
	return Model{
		modelID:            "container_list",
		activeModel:        activeModel,
		auditLogsPath:      auditLogsPath,
		timelineRepository: timelineRepository,
		selectedIndex:      -1,
		keyMap:             DefaultKeyMap(),
		styles:             DefaultStyles(),
	}
}

func (t Model) Init() tea.Cmd {
	return nil
}

func (t Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch m := msg.(type) {
	case messages.ComponentSizeMsg:
		t.width, t.height = m.Width, m.Height

	case messages.ExecutionEventHighlighted:
		t.clear()
		t.executionEventName = m.ExecutionEvent
		cmd = t.load(m.ExecutionEvent)

	case messages.ExecutionEventSelected:
		t.activeModel.SetActiveModel(t.modelID)
		t.entered = true
		cmd = t.selectFirst()

	case messages.TimelineUnfocused:
		t.activeModel.SetActiveModel(t.modelID)

	case containersLoaded:
		cmd = t.handleLoaded(m)

	case tea.KeyMsg:
		// If we're not the active model, ignore key events
		if t.activeModel.IsActive(t.modelID) {
			cmd = t.handleKey(m)
		}
	}

	t.scrollToSelection()

	return t, cmd
}

func (t *Model) clear() {
	t.containers = nil
	t.loaded = false
	t.err = nil
	t.selectedIndex = -1
	t.scrollOffset = 0
}

func (t Model) load(executionEventName string) tea.Cmd {
	return func() tea.Msg {
		entries, err := t.timelineRepository.Load(filepath.Join(t.auditLogsPath, executionEventName, timelineFile))
		if err != nil {
			return containersLoaded{
				executionEventName: executionEventName,
				err:                fmt.Errorf("failed to load timeline: %w", err),
			}
		}

		return containersLoaded{
			executionEventName: executionEventName,
			containers:         domain.NewTimeline(entries).Containers,
		}
	}
}

func (t *Model) handleLoaded(m containersLoaded) tea.Cmd {
	// Drop results for a command that is no longer highlighted
	if m.executionEventName != t.executionEventName {
		return nil
	}

	t.containers = m.containers
	t.err = m.err
	t.loaded = true

	// Report that there are no containers straight away, so that the panes are not
	// left empty until the command is selected
	if t.entered || len(t.containers) == 0 {
		return t.selectFirst()
	}

	return nil
}

// selectFirst selects the first container, or reports that there are none. It does
// nothing until the containers have loaded.
func (t *Model) selectFirst() tea.Cmd {
	if !t.loaded || t.err != nil {
		return nil
	}

	if len(t.containers) > 0 {
		t.selectedIndex = 0
	}

	return t.containerSelectedCmd()
}

func (t *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	if key.Matches(msg, t.keyMap.Escape) {
		t.entered = false
		t.selectedIndex = -1

		return func() tea.Msg {
			return messages.ExecutionEventDeselected{}
		}
	}

	// Nothing to navigate if there are no containers
	if t.selectedIndex < 0 {
		return nil
	}

	switch {
	case key.Matches(msg, t.keyMap.Enter):
		return func() tea.Msg {
			return messages.TimelineFocused{}
		}

	case key.Matches(msg, t.keyMap.LineUp) && t.selectedIndex > 0:
		t.selectedIndex--

		return t.containerSelectedCmd()

	case key.Matches(msg, t.keyMap.LineDown) && t.selectedIndex < len(t.containers)-1:
		t.selectedIndex++

		return t.containerSelectedCmd()
	}

	return nil
}

func (t Model) containerSelectedCmd() tea.Cmd {
	selected := messages.ContainerSelected{ExecutionEventName: t.executionEventName}
	if t.selectedIndex >= 0 {
		selected.Container = &t.containers[t.selectedIndex]
	}

	return func() tea.Msg {
		return selected
	}
}

func (t Model) View() tea.View {
	lines, _, _ := t.renderLines()
	lines = lines[min(t.scrollOffset, len(lines)):]

	return tea.NewView(
		lipgloss.NewStyle().
			Width(t.width).
			MaxWidth(t.width).
			Height(t.height).
			MaxHeight(t.height).
			Render(strings.Join(lines, "\n")),
	)
}

// scrollToSelection scrolls the least distance needed to show the selected container.
func (t *Model) scrollToSelection() {
	lines, selectionStart, selectionEnd := t.renderLines()

	if selectionEnd > 0 {
		t.scrollOffset = max(t.scrollOffset, selectionEnd-t.height)
		t.scrollOffset = min(t.scrollOffset, selectionStart)
	}

	// Do not leave unused space below the list
	t.scrollOffset = max(0, min(t.scrollOffset, len(lines)-t.height))
}

// renderLines renders the whole list, wrapped to the width of the pane. It also
// returns the range of lines taken by the selected container, which is empty when
// nothing is selected.
func (t Model) renderLines() ([]string, int, int) {
	if t.err != nil {
		return t.wrap(t.styles.Error.Render(t.err.Error())), 0, 0
	}

	var lines []string
	selectionStart, selectionEnd := 0, 0

	for i, container := range t.containers {
		name := container.Name
		if i == t.selectedIndex {
			name = t.styles.Selected.Render(name)
			selectionStart = len(lines)
		}

		// A container takes more than one line when its name is wider than the pane
		lines = append(lines, t.wrap(" "+t.renderStatus(container.Status)+" "+name)...)

		if i == t.selectedIndex {
			selectionEnd = len(lines)
		}
	}

	return lines, selectionStart, selectionEnd
}

func (t Model) wrap(content string) []string {
	return strings.Split(lipgloss.NewStyle().Width(t.width).Render(content), "\n")
}

// renderStatus uses a different symbol for each status, so that they can be told
// apart without colour.
func (t Model) renderStatus(status domain.ContainerStatus) string {
	switch status {
	case domain.ContainerFailed:
		return t.styles.Failed.Render("✗")
	case domain.ContainerIncomplete:
		return t.styles.Incomplete.Render("…")
	default:
		return t.styles.Succeeded.Render("✓")
	}
}
