package container_timeline

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/domain"
)

const outputFileSuffix = ".out"
const headerHeight = 1

type Option func(model *Model)

type Model struct {
	activeModel *layout.ActiveModel

	modelID string
	width   int
	height  int

	auditLogsPath string
	logReader     domain.LogReader

	// live is whether the timeline is that of the running command. It is then built from
	// startedAt, and entries and received, which have every entry and the output of every
	// step, by step ID, for all containers
	live      bool
	startedAt time.Time
	entries   []domain.TimelineEntry
	received  map[string][]byte

	// selection is nil until a container is selected
	selection     *selection
	noWorkflows   bool
	containerName string
	workflows     []workflowView
	outputs       map[string]stepOutput
	loading       bool
	selectedIndex int

	viewport viewport.Model

	keyMap KeyMap
	styles Styles
}

func DefaultStyles() Styles {
	return Styles{
		Title:      lipgloss.NewStyle().Bold(true),
		Selected:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212")),
		Succeeded:  lipgloss.NewStyle().Foreground(lipgloss.Color("42")),
		Failed:     lipgloss.NewStyle().Foreground(lipgloss.Color("196")),
		Incomplete: lipgloss.NewStyle().Foreground(lipgloss.Color("214")),
		StepName:   lipgloss.NewStyle().Bold(true),
		Command:    lipgloss.NewStyle().Foreground(lipgloss.Color("39")),
		Muted:      lipgloss.NewStyle().Foreground(lipgloss.Color("245")),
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
		Toggle: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "expand or collapse"),
		),
		Top: key.NewBinding(
			key.WithKeys("home", "g"),
			key.WithHelp("g/home", "top"),
		),
		Bottom: key.NewBinding(
			key.WithKeys("end", "G"),
			key.WithHelp("G/end", "bottom"),
		),
		Escape: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "back"),
		),
	}
}

// WithLiveUpdates shows the timeline of the running command, from the messages about it.
func WithLiveUpdates(startedAt time.Time) Option {
	return func(model *Model) {
		model.live = true
		model.startedAt = startedAt
		model.received = make(map[string][]byte)
	}
}

func NewModel(
	activeModel *layout.ActiveModel,
	auditLogsPath string,
	logReader domain.LogReader,
	opts ...Option,
) Model {
	model := Model{
		modelID:       "container_timeline",
		activeModel:   activeModel,
		auditLogsPath: auditLogsPath,
		logReader:     logReader,
		viewport:      viewport.New(),
		keyMap:        DefaultKeyMap(),
		styles:        DefaultStyles(),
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
		t.resize(m.Width, m.Height)

	case messages.ExecutionEventHighlighted:
		t.clear()

	case messages.ExecutionEventDeselected:
		// The command is still highlighted, so it still has no workflows
		if !t.noWorkflows {
			t.clear()
		}

	case messages.ContainerDeselected:
		t.clear()

	case messages.ContainerSelected:
		cmd = t.selectContainer(m)

	case outputLoaded:
		t.handleLoaded(m)

	case messages.TimelineFocused:
		if t.selection != nil {
			t.activeModel.SetActiveModel(t.modelID)
		}

	case tea.KeyMsg:
		// If we're not the active model, ignore key events
		if t.activeModel.IsActive(t.modelID) {
			cmd = t.handleKey(m)
		}

	default:
		if t.live {
			t.updateLive(msg)
		}
	}

	return t, cmd
}

// updateLive handles the messages about the running command.
func (t *Model) updateLive(msg tea.Msg) {
	switch m := msg.(type) {
	case messages.TimelineEntryReceived:
		t.addEntry(m.Entry)

	case messages.StepOutputReceived:
		t.addOutput(m)

	case messages.ExecutionEventEnded:
		t.noWorkflows = len(domain.NewTimeline(t.startedAt, t.entries).Containers) == 0
	}
}

func (t *Model) resize(width int, height int) {
	if width != t.width {
		t.discardBodies()
	}

	t.width, t.height = width, height
	t.viewport.SetWidth(width)
	t.viewport.SetHeight(max(0, height-headerHeight))
	t.refresh()
	t.scrollToSelection()
}

func (t *Model) clear() {
	t.selection = nil
	t.noWorkflows = false
	t.containerName = ""
	t.workflows = nil
	t.outputs = nil
	t.loading = false
	t.selectedIndex = 0
	t.refresh()
}

func (t *Model) selectContainer(m messages.ContainerSelected) tea.Cmd {
	t.clear()

	if m.Container == nil {
		t.noWorkflows = true

		return nil
	}

	t.selection = &selection{
		executionEventName: m.ExecutionEventName,
		fullContainerName:  m.Container.FullName,
	}
	t.containerName = m.Container.Name

	// Use what was received, because it can be newer than the message
	if t.live {
		t.updateWorkflows()
		t.showReceivedOutput()

		return nil
	}

	t.loading = true

	for _, workflow := range m.Container.Workflows {
		t.workflows = append(t.workflows, workflowView{
			timeline: workflow,
			expanded: startsExpanded(workflow.Status),
		})
	}

	return t.load(*t.selection, m.Container.Workflows)
}

func (t *Model) addEntry(entry domain.TimelineEntry) {
	t.entries = append(t.entries, entry)

	if t.isSelected(entry.FullContainerName) {
		t.updateWorkflows()
	}
}

func (t *Model) addOutput(m messages.StepOutputReceived) {
	t.received[m.StepID] = append(t.received[m.StepID], m.Output...)

	if t.isSelected(m.FullContainerName) {
		t.outputs[m.StepID] = stepOutput{content: formatOutput(t.received[m.StepID])}
		t.discardBodies()
		t.refresh()
	}
}

func (t Model) isSelected(fullContainerName string) bool {
	return t.selection != nil && t.selection.fullContainerName == fullContainerName
}

// updateWorkflows builds the workflows of the selected container from the entries
// received. It keeps the selected workflow, and which workflows are expanded.
func (t *Model) updateWorkflows() {
	previous := t.workflows
	previousIndex := t.selectedIndex
	t.workflows = nil

	for _, container := range domain.NewTimeline(t.startedAt, t.entries).Containers {
		if !t.isSelected(container.FullName) {
			continue
		}

		for i, workflow := range container.Workflows {
			expanded := startsExpanded(workflow.Status)

			if j := indexOfWorkflow(previous, workflow); j >= 0 {
				expanded = previous[j].expanded

				if j == previousIndex {
					t.selectedIndex = i
				}
			}

			t.workflows = append(t.workflows, workflowView{timeline: workflow, expanded: expanded})
		}
	}

	t.refresh()
}

// showReceivedOutput shows the output received before the container was selected.
func (t *Model) showReceivedOutput() {
	t.outputs = make(map[string]stepOutput)

	for _, workflow := range t.workflows {
		for _, step := range workflow.timeline.Steps {
			t.outputs[step.ID] = stepOutput{content: formatOutput(t.received[step.ID])}
		}
	}

	t.discardBodies()
	t.refresh()
}

// indexOfWorkflow finds a workflow by its name and offset, because a workflow can run
// more than once during a command. It returns -1 if there is none.
func indexOfWorkflow(views []workflowView, workflow domain.WorkflowTimeline) int {
	return slices.IndexFunc(views, func(view workflowView) bool {
		return view.timeline.Name == workflow.Name && view.timeline.Offset == workflow.Offset
	})
}

// startsExpanded draws attention to the workflows that did not go well.
func startsExpanded(status domain.WorkflowStatus) bool {
	switch status {
	case domain.WorkflowFailed, domain.WorkflowTimedOut, domain.WorkflowIncomplete:
		return true
	default:
		return false
	}
}

// load reads the output of every step of the container, so that expanding a workflow
// does not have to wait.
func (t Model) load(sel selection, workflows []domain.WorkflowTimeline) tea.Cmd {
	return func() tea.Msg {
		outputs := make(map[string]stepOutput)

		for _, workflow := range workflows {
			for _, step := range workflow.Steps {
				content, err := t.readOutput(filepath.Join(
					t.auditLogsPath,
					sel.executionEventName,
					workflow.Name,
					step.ID+outputFileSuffix,
				))

				outputs[step.ID] = stepOutput{content: content, err: err}
			}
		}

		return outputLoaded{selection: sel, outputs: outputs}
	}
}

func (t Model) readOutput(filePath string) (string, error) {
	reader, err := t.logReader.NewReader(filePath)
	if err != nil {
		// Output files are only written when a step produces output
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}

		return "", err
	}

	defer func() {
		_ = reader.Close()
	}()

	data, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}

	return formatOutput(data), nil
}

// formatOutput converts all line endings to line feeds.
func formatOutput(data []byte) string {
	output := strings.ReplaceAll(string(data), "\r\n", "\n")
	output = strings.ReplaceAll(output, "\r", "\n")

	return strings.TrimSuffix(output, "\n")
}

func (t *Model) handleLoaded(m outputLoaded) {
	// Drop results for a container that is no longer selected
	if t.selection == nil || *t.selection != m.selection {
		return
	}

	t.outputs = m.outputs
	t.loading = false

	t.discardBodies()
	t.refresh()
}

// discardBodies makes the steps be rendered again, for new output or a new width.
func (t *Model) discardBodies() {
	for i := range t.workflows {
		t.workflows[i].body = nil
	}
}

func (t *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	if key.Matches(msg, t.keyMap.Escape) {
		return func() tea.Msg {
			return messages.TimelineUnfocused{}
		}
	}

	// Nothing to navigate until the output has loaded
	if t.loading || len(t.workflows) == 0 {
		return nil
	}

	var cmd tea.Cmd

	switch {
	case key.Matches(msg, t.keyMap.LineUp):
		t.selectWorkflow(t.selectedIndex - 1)

	case key.Matches(msg, t.keyMap.LineDown):
		t.selectWorkflow(t.selectedIndex + 1)

	case key.Matches(msg, t.keyMap.Toggle):
		workflow := &t.workflows[t.selectedIndex]
		workflow.expanded = !workflow.expanded
		t.refresh()
		t.scrollToSelection()

	case key.Matches(msg, t.keyMap.Top):
		t.viewport.GotoTop()

	case key.Matches(msg, t.keyMap.Bottom):
		t.viewport.GotoBottom()

	default:
		// The viewport handles the page and half-page keys
		t.viewport, cmd = t.viewport.Update(msg)
	}

	return cmd
}

func (t *Model) selectWorkflow(index int) {
	if index < 0 || index >= len(t.workflows) {
		return
	}

	t.selectedIndex = index
	t.refresh()
	t.scrollToSelection()
}

// scrollToSelection scrolls the least distance needed to show the heading of the
// selected workflow, with as much of the workflow below it as fits.
func (t *Model) scrollToSelection() {
	if t.loading || t.selectedIndex >= len(t.workflows) {
		return
	}

	workflow := t.workflows[t.selectedIndex]
	height := t.viewport.Height()

	offset := max(t.viewport.YOffset(), min(workflow.end, workflow.start+height)-height)
	t.viewport.SetYOffset(min(offset, workflow.start))
}

// refresh updates the content of the viewport. Lines are wrapped here and not by the
// viewport, so that it is known which lines each workflow takes.
func (t *Model) refresh() {
	var lines []string

	if !t.loading {
		nameWidth := t.workflowNameWidth()

		for i := range t.workflows {
			workflow := &t.workflows[i]
			workflow.start = len(lines)
			lines = append(lines, t.wrap(t.renderHeading(*workflow, i == t.selectedIndex, nameWidth), 0)...)

			if workflow.expanded {
				if workflow.body == nil {
					workflow.body = t.renderSteps(workflow.timeline.Steps)
				}

				lines = append(lines, workflow.body...)
			}

			workflow.end = len(lines)
		}
	}

	t.viewport.SetContentLines(lines)
}

func (t Model) View() tea.View {
	switch {
	case t.noWorkflows:
		return t.renderMessage("No workflows ran for this command")
	case t.selection == nil:
		return t.renderMessage("Select a container to view its timeline")
	case t.loading:
		return t.renderMessage("Loading…")
	}

	return tea.NewView(
		lipgloss.NewStyle().
			Width(t.width).
			MaxWidth(t.width).
			Height(t.height).
			MaxHeight(t.height).
			Render(t.renderHeader() + "\n" + t.viewport.View()),
	)
}
