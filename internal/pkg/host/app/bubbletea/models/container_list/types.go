package container_list

import (
	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"

	"github.com/spaulg/solo/internal/pkg/host/domain"
)

type Styles struct {
	Selected   lipgloss.Style
	Succeeded  lipgloss.Style
	Failed     lipgloss.Style
	Incomplete lipgloss.Style
	Error      lipgloss.Style
}

type KeyMap struct {
	LineUp   key.Binding
	LineDown key.Binding
	Escape   key.Binding
	Enter    key.Binding
}

// containersLoaded carries the containers of a recorded command, and what the orchestrator
// did for it.
type containersLoaded struct {
	executionEventName string
	orchestrator       domain.OrchestratorTimeline
	containers         []domain.ContainerTimeline
	err                error
}
