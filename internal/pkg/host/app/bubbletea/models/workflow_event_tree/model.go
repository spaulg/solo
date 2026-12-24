package workflow_event_tree

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/tree"

	"github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/domain"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
)

type Orientation int

type Model struct {
	activeModel *layout.ActiveModel

	modelID string
	width   int
	height  int

	auditLogsPath              string
	containerStepMapRepository domain.ContainerStepMapRepository

	executionEventName   string
	workflowContainerMap map[wms.WorkflowName]map[string][]string

	// selected is nil when nothing is selected
	selected *entry

	// entryStates and waitingContainers are only used for a live execution event
	entryStates       map[entry]entryState
	waitingContainers []string

	// scrollOffset is the number of lines hidden above the top of the pane
	scrollOffset int
	// overscroll is the number of further lines hidden to show rows below the
	// last entry, which cannot be selected
	overscroll int

	keyMap KeyMap
	styles Styles
}

type WorkflowMeta map[string][]string

type WorkflowEventLoaded struct {
	executionEvent       string
	workflowContainerMap map[wms.WorkflowName]map[string][]string
}

func DefaultStyles() Styles {
	return Styles{
		Selected: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212")),
		Node:     lipgloss.NewStyle(),

		Waiting:   lipgloss.NewStyle().Foreground(lipgloss.Color("245")),
		Running:   lipgloss.NewStyle().Foreground(lipgloss.Color("39")),
		Succeeded: lipgloss.NewStyle().Foreground(lipgloss.Color("42")),
		Failed:    lipgloss.NewStyle().Foreground(lipgloss.Color("196")),
		Warning:   lipgloss.NewStyle().Foreground(lipgloss.Color("214")),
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
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "view output"),
		),
	}
}

// WithLive shows the given execution event while it is still running, using
// messages instead of recorded files. The tree has focus from the start, and Esc
// does nothing because there is no list of execution events to return to.
func WithLive(executionEventName string) Option {
	return func(model *Model) {
		model.executionEventName = executionEventName
		model.keyMap.Escape.SetEnabled(false)
		model.activeModel.SetActiveModel(model.modelID)
	}
}

func NewModel(
	activeModel *layout.ActiveModel,
	auditLogsPath string,
	containerStepMapRepository domain.ContainerStepMapRepository,
	opts ...Option,
) Model {
	model := Model{
		modelID:                    "workflow_event_tree",
		activeModel:                activeModel,
		auditLogsPath:              auditLogsPath,
		containerStepMapRepository: containerStepMapRepository,
		workflowContainerMap:       make(map[wms.WorkflowName]map[string][]string),
		entryStates:                make(map[entry]entryState),
		styles:                     DefaultStyles(),
		keyMap:                     DefaultKeyMap(),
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
		cmd = t.loadExecutionEvent(m.ExecutionEvent)

	case messages.ExecutionEventSelected:
		t.activeModel.SetActiveModel(t.modelID)
		cmd = t.selectFirstRow()

	case messages.WorkflowEventOutputUnfocused:
		t.activeModel.SetActiveModel(t.modelID)

	case WorkflowEventLoaded:
		t.executionEventName = m.executionEvent
		t.workflowContainerMap = m.workflowContainerMap
		t.scrollOffset = 0

		// The selection was made before this execution event finished loading
		if t.selected != nil && t.selectedIndex() < 0 {
			cmd = t.selectFirstRow()
		}

	case tea.KeyMsg:
		// If we're not the active model, ignore key events
		if t.activeModel.IsActive(t.modelID) {
			cmd = t.handleKey(m)
		}

	case messages.WorkflowContainerUpdated:
		cmd = t.updateEntry(m)

	case messages.WaitingContainersChanged:
		t.waitingContainers = slices.Sorted(slices.Values(m.ContainerNames))

	default:
		// Nothing shown has changed
		return t, nil
	}

	t.scrollToSelection()

	return t, cmd
}

func (t Model) loadExecutionEvent(executionEvent string) tea.Cmd {
	return func() tea.Msg {
		workflowContainerMap := make(map[wms.WorkflowName]map[string][]string)

		// todo: validate that the directory being loaded is for a workflow

		executionEventPath := filepath.Join(t.auditLogsPath, executionEvent)
		for workflowNameString, containerStepMap := range t.containerStepMapRepository.Walk(
			executionEventPath,
			"container_step_map.meta.json",
		) {
			workflowName := wms.WorkflowNameFromString(workflowNameString)
			if workflowName == wms.Undefined {
				continue
			}

			if _, ok := workflowContainerMap[workflowName]; !ok {
				workflowContainerMap[workflowName] = make(map[string][]string)
			}

			maps.Copy(workflowContainerMap[workflowName], containerStepMap)
		}

		return WorkflowEventLoaded{
			executionEvent:       executionEvent,
			workflowContainerMap: workflowContainerMap,
		}
	}
}

// updateEntry adds an entry or changes its state. The first entry to be added is
// selected.
func (t *Model) updateEntry(msg messages.WorkflowContainerUpdated) tea.Cmd {
	workflowName := wms.WorkflowNameFromString(msg.WorkflowName)
	if workflowName == wms.Undefined {
		return nil
	}

	if _, ok := t.workflowContainerMap[workflowName]; !ok {
		t.workflowContainerMap[workflowName] = make(map[string][]string)
	}

	if _, ok := t.workflowContainerMap[workflowName][msg.ContainerName]; !ok {
		t.workflowContainerMap[workflowName][msg.ContainerName] = nil
	}

	t.entryStates[entry{workflowName: workflowName, containerName: msg.ContainerName}] = entryState{
		state:  msg.State,
		detail: msg.Detail,
	}

	if t.selected == nil {
		return t.selectFirstRow()
	}

	return nil
}

// entries lists the selectable rows in display order.
func (t Model) entries() []entry {
	var entries []entry

	for _, workflowName := range wms.WorkflowNames {
		for _, containerName := range slices.Sorted(maps.Keys(t.workflowContainerMap[workflowName])) {
			entries = append(entries, entry{workflowName: workflowName, containerName: containerName})
		}
	}

	return entries
}

// selectedIndex returns the position of the selection within entries, or -1.
func (t Model) selectedIndex() int {
	if t.selected == nil {
		return -1
	}

	return slices.Index(t.entries(), *t.selected)
}

// selectFirstRow selects the first container of the first workflow, if there is one.
func (t *Model) selectFirstRow() tea.Cmd {
	t.selected = nil

	return t.selectRow(0)
}

// selectRow selects the entry at the given position. It does nothing if there
// is no such entry.
func (t *Model) selectRow(index int) tea.Cmd {
	entries := t.entries()
	if index < 0 || index >= len(entries) {
		return nil
	}

	t.selected = &entries[index]
	t.overscroll = 0

	return t.workflowEventSelectedCmd()
}

func (t *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	// If receiving an escape, deselect the execution event
	if key.Matches(msg, t.keyMap.Escape) {
		t.selected = nil

		return func() tea.Msg {
			return messages.ExecutionEventDeselected{}
		}
	}

	index := t.selectedIndex()

	switch {
	case key.Matches(msg, t.keyMap.LineUp) && t.overscroll > 0:
		t.overscroll--

		return nil

	case key.Matches(msg, t.keyMap.LineDown) && index == len(t.entries())-1:
		// Limited to the rows there are by scrollToSelection
		t.overscroll++

		return nil
	}

	// Nothing to navigate if the execution event has no workflows
	if index < 0 {
		return nil
	}

	switch {
	case key.Matches(msg, t.keyMap.Enter):
		return func() tea.Msg {
			return messages.WorkflowEventOutputFocused{}
		}

	case key.Matches(msg, t.keyMap.LineUp):
		return t.selectRow(index - 1)

	case key.Matches(msg, t.keyMap.LineDown):
		return t.selectRow(index + 1)
	}

	return nil
}

func (t Model) View() tea.View {
	lines, _, _ := t.renderLines()
	lines = lines[min(t.scrollOffset+t.overscroll, len(lines)):]

	return tea.NewView(
		lipgloss.NewStyle().
			Width(t.width).
			MaxWidth(t.width).
			Height(t.height).
			MaxHeight(t.height).
			Render(strings.Join(lines, "\n")),
	)
}

// scrollToSelection scrolls the least distance needed to show the selected row.
func (t *Model) scrollToSelection() {
	lines, selectionStart, selectionEnd := t.renderLines()

	if selectionEnd > 0 {
		t.scrollOffset = min(t.scrollOffset, selectionStart)
		t.scrollOffset = max(t.scrollOffset, selectionEnd-t.height)
	}

	// Do not leave unused space below the tree
	lastOffset := max(0, len(lines)-t.height)
	t.scrollOffset = max(0, min(t.scrollOffset, lastOffset))
	t.overscroll = min(t.overscroll, lastOffset-t.scrollOffset)
}

// renderLines renders the whole tree, wrapped to the width of the pane. It also
// returns the range of lines to keep in view for the selected row, which includes
// the workflow name when its first container is selected. The range is empty when
// nothing is selected.
func (t Model) renderLines() ([]string, int, int) {
	treeView := tree.Root("")
	rowCount, firstRow, lastRow := 0, -1, -1

	for _, workflowName := range wms.WorkflowNames {
		if _, ok := t.workflowContainerMap[workflowName]; !ok {
			continue
		}

		child := tree.New()
		child = child.Root(workflowName.String())
		rowCount++

		for containerIndex, containerName := range slices.Sorted(maps.Keys(t.workflowContainerMap[workflowName])) {
			row := entry{workflowName: workflowName, containerName: containerName}
			selected := t.selected != nil && *t.selected == row

			if selected {
				firstRow, lastRow = rowCount, rowCount

				if containerIndex == 0 {
					firstRow--
				}
			}

			child.Child(t.renderEntry(row, selected))
			rowCount++
		}

		treeView.Child(child)
	}

	if len(t.waitingContainers) > 0 {
		child := tree.Root("waiting")
		for _, containerName := range t.waitingContainers {
			child.Child(t.styles.Waiting.Render("○ " + containerName))
		}

		treeView.Child(child)
	}

	var lines []string
	selectionStart, selectionEnd := 0, 0

	// A row takes more than one line when it is wider than the pane
	for row, content := range strings.Split(treeView.String(), "\n") {
		if row == firstRow {
			selectionStart = len(lines)
		}

		lines = append(lines, strings.Split(lipgloss.NewStyle().Width(t.width).Render(content), "\n")...)

		if row == lastRow {
			selectionEnd = len(lines)
		}
	}

	return lines, selectionStart, selectionEnd
}

// renderEntry renders a container's name, with its state if that is known. Each
// state has its own symbol and wording, so that none relies on colour.
func (t Model) renderEntry(row entry, selected bool) string {
	style := lipgloss.NewStyle()
	symbol, wording := "", ""

	details := make([]string, 0, 2)
	if detail := t.entryStates[row].detail; detail != "" {
		details = append(details, detail)
	}

	switch t.entryStates[row].state {
	case messages.WorkflowContainerRunning:
		style, symbol, wording = t.styles.Running, "● ", " running"
	case messages.WorkflowContainerSucceeded:
		style, symbol, wording = t.styles.Succeeded, "✓ ", " succeeded"
	case messages.WorkflowContainerFailed:
		style, symbol, wording = t.styles.Failed, "✗ ", " failed"
	case messages.WorkflowContainerWarning:
		style, symbol, wording = t.styles.Warning, "! ", " failed"
		details = append(details, "warning")
	}

	if len(details) > 0 {
		wording += " (" + strings.Join(details, ", ") + ")"
	}

	if selected {
		return t.styles.Selected.Render(symbol + row.containerName + wording)
	}

	return style.Render(symbol + row.containerName + wording)
}

func (t Model) workflowEventSelectedCmd() tea.Cmd {
	selected := messages.WorkflowEventSelected{
		ExecutionEventName: t.executionEventName,
		WorkflowName:       t.selected.workflowName.String(),
		ContainerName:      t.selected.containerName,
	}

	return func() tea.Msg {
		return selected
	}
}
