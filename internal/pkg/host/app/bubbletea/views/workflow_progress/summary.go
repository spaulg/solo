package workflow_progress

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
)

// Summary describes the final state of every container, with the reason for every
// failure. It is empty if nothing was displayed.
func (t View) Summary() string {
	if !t.displayed {
		return ""
	}

	var sb strings.Builder
	_, _ = fmt.Fprintf(&sb, "%s: %s\n", t.title, t.result())

	for _, containerName := range t.state.containerNames() {
		sb.WriteString("  " + t.containerSummary(containerName) + "\n")

		for _, workflowName := range workflowcommon.WorkflowNames {
			entry, ok := t.state.entries[entryKey{workflowName: workflowName, containerName: containerName}]
			if !ok {
				continue
			}

			switch {
			case entry.hasFailed():
				_, _ = fmt.Fprintf(&sb, "      %s: %s\n", workflowName, entry.reason)
			case entry.state == messages.WorkflowContainerRunning:
				_, _ = fmt.Fprintf(&sb, "      %s: still running\n", workflowName)
			}
		}
	}

	return sb.String()
}

// containerSummary describes a container by the worst state of its workflows.
func (t View) containerSummary(containerName string) string {
	counts := make(map[messages.WorkflowContainerState]int)
	total := 0

	for key, entry := range t.state.entries {
		if key.containerName == containerName {
			counts[entry.state]++
			total++
		}
	}

	switch {
	case counts[messages.WorkflowContainerFailed] > 0:
		return "✗ " + containerName + " failed"
	case counts[messages.WorkflowContainerRunning] > 0:
		return "● " + containerName + " did not finish"
	case t.state.waiting[containerName]:
		return "○ " + containerName + " did not report in"
	case counts[messages.WorkflowContainerWarning] > 0:
		return "! " + containerName + " failed (warning)"
	case total == 0:
		return "– " + containerName + " had no steps to run"
	default:
		return "✓ " + containerName + " succeeded"
	}
}

// containerNames lists every container that was waited for or reported in.
func (t *progressState) containerNames() []string {
	names := maps.Clone(t.waiting)
	for key := range t.entries {
		names[key.containerName] = true
	}

	return slices.Sorted(maps.Keys(names))
}
