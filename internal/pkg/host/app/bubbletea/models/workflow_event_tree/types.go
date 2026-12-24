package workflow_event_tree

import (
	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"

	"github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
)

type Option func(model *Model)

type Styles struct {
	Node     lipgloss.Style
	Selected lipgloss.Style

	Waiting   lipgloss.Style
	Running   lipgloss.Style
	Succeeded lipgloss.Style
	Failed    lipgloss.Style
	Warning   lipgloss.Style
}

type KeyMap struct {
	LineUp   key.Binding
	LineDown key.Binding
	Escape   key.Binding
	Enter    key.Binding
}

// entry identifies a selectable row: a container under a workflow.
type entry struct {
	workflowName  wms.WorkflowName
	containerName string
}

// entryState is the live state of an entry.
type entryState struct {
	state  messages.WorkflowContainerState
	detail string
}
