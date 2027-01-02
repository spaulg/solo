package execution_event_overview

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/models/container_list"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/models/container_timeline"
	"github.com/spaulg/solo/internal/pkg/host/domain"
)

type Option func(options *options)

// options are those of the sub models, which are created with them.
type options struct {
	containerList     []container_list.Option
	containerTimeline []container_timeline.Option
}

type Model struct {
	layoutManager *layout.Manager

	width  int
	height int

	containerList     tea.Model
	containerTimeline tea.Model
}

// WithLiveUpdates shows the running command, from the messages about it. Times are measured
// from startedAt.
func WithLiveUpdates(startedAt time.Time) Option {
	return func(options *options) {
		options.containerList = append(options.containerList, container_list.WithLiveUpdates(startedAt))
		options.containerTimeline = append(options.containerTimeline, container_timeline.WithLiveUpdates(startedAt))
	}
}

func NewModel(
	activeModel *layout.ActiveModel,
	auditLogsPath string,
	executionEventRepository domain.ExecutionEventRepository,
	timelineRepository domain.TimelineRepository,
	logReader domain.LogReader,
	opts ...Option,
) Model {
	var subModelOptions options
	for _, opt := range opts {
		opt(&subModelOptions)
	}

	return Model{
		layoutManager: layout.NewLayoutManager(
			layout.HorizontalLayoutDirection,
			[]layout.Spec{
				layout.NewPercentageLayoutSpec(20, lipgloss.NewStyle().Border(lipgloss.RoundedBorder())),
				layout.NewFillLayoutSpec(lipgloss.NewStyle().Border(lipgloss.RoundedBorder())),
			},
		),
		containerList: container_list.NewModel(
			activeModel,
			auditLogsPath,
			executionEventRepository,
			timelineRepository,
			subModelOptions.containerList...,
		),
		containerTimeline: container_timeline.NewModel(
			activeModel,
			auditLogsPath,
			logReader,
			subModelOptions.containerTimeline...,
		),
	}
}

func (t Model) Init() tea.Cmd {
	return nil
}

func (t Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch m := msg.(type) {
	case messages.ComponentSizeMsg:
		t.width, t.height = m.Width, m.Height

		cmds = append(cmds, t.layoutManager.ResizeComponents(
			t.width,
			t.height,
			&t.containerList,
			&t.containerTimeline,
		)...)

	default:
		// Forward message
		for _, model := range []*tea.Model{
			&t.containerList,
			&t.containerTimeline,
		} {
			*model, cmd = (*model).Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	return t, tea.Batch(cmds...)
}

func (t Model) View() tea.View {
	return tea.NewView(t.layoutManager.Render(
		t.containerList.View().Content,
		t.containerTimeline.View().Content,
	))
}
