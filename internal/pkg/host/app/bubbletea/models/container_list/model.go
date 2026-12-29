package container_list

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/domain"
)

const timelineFile = "events.jsonl"
const rootName = "Containers"

// rootIndex is the selected index when no container is selected. The root entry is then
// selected if a command has been entered, and nothing is if it has not.
const rootIndex = -1

// orchestratorIndex is the selected index when the orchestrator, above the root entry, is
// selected.
const orchestratorIndex = -2

type Option func(model *Model)

type Model struct {
	activeModel *layout.ActiveModel

	modelID string
	width   int
	height  int

	auditLogsPath      string
	timelineRepository domain.TimelineRepository

	// live is whether the containers are those of the running command. They are then
	// built from entries, which has every entry received. ended is set once it has ended
	live    bool
	ended   bool
	entries []domain.TimelineEntry

	executionEventName string
	orchestratorName   string
	orchestrator       domain.OrchestratorTimeline
	containers         []domain.ContainerTimeline
	loaded             bool
	err                error

	// entered is set from when a command is selected until it is left again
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

// WithLiveUpdates lists the containers of the running command, from the messages about it.
func WithLiveUpdates(orchestratorName string) Option {
	return func(model *Model) {
		model.orchestratorName = orchestratorName
		model.live = true
		model.loaded = true
		model.entered = true
		model.activeModel.SetActiveModel(model.modelID)
	}
}

func NewModel(
	activeModel *layout.ActiveModel,
	auditLogsPath string,
	timelineRepository domain.TimelineRepository,
	opts ...Option,
) Model {
	model := Model{
		modelID:            "container_list",
		activeModel:        activeModel,
		auditLogsPath:      auditLogsPath,
		timelineRepository: timelineRepository,
		selectedIndex:      rootIndex,
		keyMap:             DefaultKeyMap(),
		styles:             DefaultStyles(),
	}

	for _, opt := range opts {
		opt(&model)
	}

	return model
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
		t.orchestratorName = m.OrchestratorName
		cmd = t.load(m.ExecutionEvent)

	case messages.ExecutionEventSelected:
		t.activeModel.SetActiveModel(t.modelID)
		t.entered = true
		cmd = t.selectRoot()

	case messages.TimelineUnfocused:
		t.activeModel.SetActiveModel(t.modelID)

	case messages.TimelineEntryReceived:
		if t.live {
			t.addEntry(m.Entry)
		}

	case messages.ExecutionEventEnded:
		t.ended = true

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
	t.orchestrator = domain.OrchestratorTimeline{}
	t.containers = nil
	t.loaded = false
	t.err = nil
	t.selectedIndex = rootIndex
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

		timeline := domain.NewTimeline(entries)

		return containersLoaded{
			executionEventName: executionEventName,
			orchestrator:       timeline.Orchestrator,
			containers:         timeline.Containers,
		}
	}
}

func (t *Model) handleLoaded(m containersLoaded) tea.Cmd {
	// Drop results for a command that is no longer highlighted
	if m.executionEventName != t.executionEventName {
		return nil
	}

	t.orchestrator = m.orchestrator
	t.containers = m.containers
	t.err = m.err
	t.loaded = true

	// Report that there are no containers straight away, so that the panes are not
	// left empty until the command is selected
	if t.entered || len(t.containers) == 0 {
		return t.selectRoot()
	}

	return nil
}

// addEntry updates the orchestrator and the containers, and keeps the same one selected.
func (t *Model) addEntry(entry domain.TimelineEntry) {
	selectedName := ""
	if t.selectedIndex >= 0 {
		selectedName = t.containers[t.selectedIndex].FullName
	}

	t.entries = append(t.entries, entry)
	timeline := domain.NewTimeline(t.entries)
	t.orchestrator = timeline.Orchestrator
	t.containers = timeline.Containers

	if t.selectedIndex >= 0 {
		t.selectedIndex = slices.IndexFunc(t.containers, func(container domain.ContainerTimeline) bool {
			return container.FullName == selectedName
		})
	}
}

// selectRoot selects the root entry, or reports that there are no containers. It does
// nothing until the containers have loaded.
func (t *Model) selectRoot() tea.Cmd {
	if !t.loaded || t.err != nil {
		return nil
	}

	t.selectedIndex = rootIndex

	// The running command can still have containers
	if len(t.containers) == 0 && (!t.live || t.ended) {
		return t.containerSelectedCmd()
	}

	return containerDeselectedCmd
}

func (t *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	if key.Matches(msg, t.keyMap.Escape) {
		// There is no list of commands to return to
		if t.live {
			return nil
		}

		// Report again that there are no containers, in place of the orchestrator
		var cmd tea.Cmd
		if t.selectedIndex == orchestratorIndex && len(t.containers) == 0 {
			cmd = t.selectRoot()
		}

		t.entered = false
		t.selectedIndex = rootIndex

		return tea.Batch(cmd, func() tea.Msg {
			return messages.ExecutionEventDeselected{}
		})
	}

	// Nothing to select until the containers have loaded
	if !t.loaded || t.err != nil {
		return nil
	}

	switch {
	case key.Matches(msg, t.keyMap.Enter) && t.selectedIndex != rootIndex:
		return func() tea.Msg {
			return messages.TimelineFocused{}
		}

	case key.Matches(msg, t.keyMap.LineUp) && t.selectedIndex != orchestratorIndex:
		return t.selectIndex(t.selectedIndex - 1)

	case key.Matches(msg, t.keyMap.LineDown) && t.selectedIndex < len(t.containers)-1:
		return t.selectIndex(t.selectedIndex + 1)
	}

	return nil
}

func (t *Model) selectIndex(index int) tea.Cmd {
	t.selectedIndex = index

	switch index {
	case orchestratorIndex:
		return t.orchestratorSelectedCmd()
	case rootIndex:
		return t.selectRoot()
	default:
		return t.containerSelectedCmd()
	}
}

func containerDeselectedCmd() tea.Msg {
	return messages.ContainerDeselected{}
}

func (t Model) orchestratorSelectedCmd() tea.Cmd {
	selected := messages.OrchestratorSelected{
		ExecutionEventName: t.executionEventName,
		OrchestratorName:   t.orchestratorName,
		Orchestrator:       t.orchestrator,
	}

	return func() tea.Msg {
		return selected
	}
}

func (t Model) containerSelectedCmd() tea.Cmd {
	selected := messages.ContainerSelected{ExecutionEventName: t.executionEventName}
	if t.selectedIndex != rootIndex {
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

// scrollToSelection scrolls the least distance needed to show the selected entry.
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
// returns the range of lines taken by the selected entry, which is empty when
// nothing is selected.
func (t Model) renderLines() ([]string, int, int) {
	if t.err != nil {
		return t.wrap(t.styles.Error.Render(t.err.Error())), 0, 0
	}

	if !t.loaded {
		return nil, 0, 0
	}

	lines := t.wrap(" " + t.renderOrchestrator())
	selectionStart, selectionEnd := 0, 0

	if t.selectedIndex == orchestratorIndex {
		selectionEnd = len(lines)
	}

	root := rootName
	rootSelected := t.entered && t.selectedIndex == rootIndex
	if rootSelected {
		root = t.styles.Selected.Render(root)
		selectionStart = len(lines)
	}

	lines = append(lines, t.wrap(" "+root)...)
	if rootSelected {
		selectionEnd = len(lines)
	}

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

// renderOrchestrator renders the status last, so that the name lines up with the root entry.
func (t Model) renderOrchestrator() string {
	title := domain.OrchestratorTitle(t.orchestratorName)
	if t.selectedIndex == orchestratorIndex {
		title = t.styles.Selected.Render(title)
	}

	if t.orchestrator.Status == "" {
		return title
	}

	return title + " " + t.renderStatus(t.orchestrator.Status)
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
