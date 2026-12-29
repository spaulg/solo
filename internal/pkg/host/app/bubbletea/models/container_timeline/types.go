package container_timeline

import (
	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"

	"github.com/spaulg/solo/internal/pkg/host/domain"
)

type Styles struct {
	Title      lipgloss.Style
	Selected   lipgloss.Style
	Succeeded  lipgloss.Style
	Failed     lipgloss.Style
	Incomplete lipgloss.Style
	StepName   lipgloss.Style
	Command    lipgloss.Style
	Muted      lipgloss.Style
	Error      lipgloss.Style
}

// KeyMap excludes the page and half-page keys, which belong to the viewport.
type KeyMap struct {
	LineUp   key.Binding
	LineDown key.Binding
	Toggle   key.Binding
	Top      key.Binding
	Bottom   key.Binding
	Escape   key.Binding
}

// workflowView is a workflow of the selected container, as shown in the pane. If action is
// set, it is an action of the orchestrator instead, which cannot be expanded.
type workflowView struct {
	timeline domain.WorkflowTimeline
	action   *domain.ActionTimeline
	expanded bool

	// body holds the rendered steps, or nil if they have to be rendered again
	body []string

	// The range of lines the workflow takes in the timeline
	start int
	end   int
}

// selection identifies the container whose output is loaded. If orchestrator is set, what
// the orchestrator did is shown instead.
type selection struct {
	orchestrator       bool
	executionEventName string
	fullContainerName  string
}

type stepOutput struct {
	content string
	err     error
}

// outputLoaded carries the output of every step of a container, by step ID.
type outputLoaded struct {
	selection selection
	outputs   map[string]stepOutput
}
