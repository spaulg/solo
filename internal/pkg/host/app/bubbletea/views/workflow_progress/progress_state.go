package workflow_progress

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
)

// maxStepNameLength limits how much of a long command is used to identify a step.
const maxStepNameLength = 80

type entryKey struct {
	workflowName  workflowcommon.WorkflowName
	containerName string
}

// entryState is the state of a container's run of a workflow.
type entryState struct {
	state messages.WorkflowContainerState
	// reason describes a failure in full
	reason string
	steps  []*stepState
}

type stepState struct {
	id      string
	name    string
	running bool
	// size is the length of the output so far, in bytes
	size int64
}

// progressState holds the state of every container and workflow in the run.
type progressState struct {
	projectName string

	// waiting is true for containers that have not yet reported in
	waiting map[string]bool
	entries map[entryKey]*entryState
}

func newProgressState(projectName string) *progressState {
	return &progressState{
		projectName: projectName,
		waiting:     make(map[string]bool),
		entries:     make(map[entryKey]*entryState),
	}
}

func (t *progressState) hasContainers() bool {
	return len(t.waiting) > 0
}

func (t *progressState) hasWarnings() bool {
	for _, entry := range t.entries {
		if entry.state == messages.WorkflowContainerWarning {
			return true
		}
	}

	return false
}

// apply updates the state from an event, and returns the messages that show the change.
func (t *progressState) apply(event any) []tea.Msg {
	switch e := event.(type) {
	case *wf.ContainersAwaitedEvent:
		for _, containerName := range e.FullContainerNames {
			t.waiting[t.shortName(containerName)] = true
		}

		return []tea.Msg{t.waitingChanged()}

	case *wf.StartedEvent:
		return t.reportedIn(e.ContainerName)

	case *wf.SkippedEvent:
		return t.reportedIn(e.ContainerName)

	case *wf.StepStartedEvent:
		return append(t.reportedIn(e.ContainerName), t.stepStarted(e)...)

	case *wf.StepOutputEvent:
		return t.stepOutput(e)

	case *wf.StepCompleteEvent:
		return t.stepCompleted(e)

	case *wf.CompleteEvent:
		return append(t.reportedIn(e.ContainerName), t.completed(e)...)

	case *wf.ErrorEvent:
		return append(t.reportedIn(e.ContainerName), t.fail(
			entryKey{workflowName: e.WorkflowName, containerName: e.ContainerName},
			"error",
			fmt.Sprintf("error: %v", e.Err),
		)...)

	case *wf.TimeoutEvent:
		return t.timedOut(e)
	}

	return nil
}

// shortName returns the name used to record a container's output, which leaves out
// the project name.
func (t *progressState) shortName(fullContainerName string) string {
	return strings.TrimPrefix(fullContainerName, t.projectName+"-")
}

func (t *progressState) reportedIn(containerName string) []tea.Msg {
	if !t.waiting[containerName] {
		return nil
	}

	t.waiting[containerName] = false

	return []tea.Msg{t.waitingChanged()}
}

func (t *progressState) waitingChanged() messages.WaitingContainersChanged {
	containerNames := make([]string, 0, len(t.waiting))

	for _, containerName := range slices.Sorted(maps.Keys(t.waiting)) {
		if t.waiting[containerName] {
			containerNames = append(containerNames, containerName)
		}
	}

	return messages.WaitingContainersChanged{ContainerNames: containerNames}
}

func (t *progressState) stepStarted(e *wf.StepStartedEvent) []tea.Msg {
	key := entryKey{workflowName: e.WorkflowName, containerName: e.ContainerName}

	var msgs []tea.Msg

	entry, ok := t.entries[key]
	if !ok {
		entry = &entryState{}
		t.entries[key] = entry

		msgs = append(msgs, t.setState(key, messages.WorkflowContainerRunning, ""))
	}

	entry.steps = append(entry.steps, &stepState{
		id:      e.StepID,
		name:    stepName(e),
		running: true,
	})

	return append(msgs, messages.WorkflowStepUpdated{
		WorkflowName:     e.WorkflowName.String(),
		ContainerName:    e.ContainerName,
		StepID:           e.StepID,
		Command:          e.Command,
		Arguments:        e.Arguments,
		WorkingDirectory: e.Cwd,
	})
}

func (t *progressState) stepOutput(e *wf.StepOutputEvent) []tea.Msg {
	step := t.findStep(entryKey{workflowName: e.WorkflowName, containerName: e.ContainerName}, e.StepID)

	// The auditor records stderr, then stdout, for each event
	output := e.Stderr + e.Stdout
	if step == nil || output == "" {
		return nil
	}

	offset := step.size
	step.size += int64(len(output))

	return []tea.Msg{messages.WorkflowStepOutput{
		WorkflowName:  e.WorkflowName.String(),
		ContainerName: e.ContainerName,
		StepID:        e.StepID,
		Offset:        offset,
		Output:        output,
	}}
}

func (t *progressState) stepCompleted(e *wf.StepCompleteEvent) []tea.Msg {
	key := entryKey{workflowName: e.WorkflowName, containerName: e.ContainerName}

	step := t.findStep(key, e.StepID)
	if step == nil {
		return nil
	}

	step.running = false
	exitCode := e.ExitCode

	msgs := []tea.Msg{messages.WorkflowStepUpdated{
		WorkflowName:     e.WorkflowName.String(),
		ContainerName:    e.ContainerName,
		StepID:           e.StepID,
		Command:          e.Command,
		Arguments:        e.Arguments,
		WorkingDirectory: e.Cwd,
		ExitCode:         &exitCode,
	}}

	if exitCode != 0 {
		msgs = append(msgs, t.fail(
			key,
			fmt.Sprintf("exit %d", exitCode),
			fmt.Sprintf("step `%s` failed with exit code %d", step.name, exitCode),
		)...)
	}

	return msgs
}

func (t *progressState) completed(e *wf.CompleteEvent) []tea.Msg {
	key := entryKey{workflowName: e.WorkflowName, containerName: e.ContainerName}

	if !e.Successful {
		return t.fail(key, "", "did not complete successfully")
	}

	// A workflow without steps has no entry, and a failure is final
	entry, ok := t.entries[key]
	if !ok || entry.state != messages.WorkflowContainerRunning {
		return nil
	}

	return []tea.Msg{t.setState(key, messages.WorkflowContainerSucceeded, "")}
}

func (t *progressState) timedOut(e *wf.TimeoutEvent) []tea.Msg {
	containerName := t.shortName(e.FullContainerName)
	key := entryKey{workflowName: e.WorkflowName, containerName: containerName}

	reason := "timed out"
	if entry, ok := t.entries[key]; ok {
		if step := entry.runningStep(); step != nil {
			reason = fmt.Sprintf("timed out during step `%s`", step.name)
		}
	}

	return append(t.reportedIn(containerName), t.fail(key, "timed out", reason)...)
}

// fail marks an entry as failed, unless it already is. The command carries on if
// the workflow runs before stopping or destroying, so that is only a warning.
func (t *progressState) fail(key entryKey, detail string, reason string) []tea.Msg {
	entry, ok := t.entries[key]
	if !ok {
		entry = &entryState{}
		t.entries[key] = entry
	}

	if entry.hasFailed() {
		return nil
	}

	entry.reason = reason

	state := messages.WorkflowContainerFailed
	if key.workflowName == workflowcommon.PreStopContainer || key.workflowName == workflowcommon.PreDestroyContainer {
		state = messages.WorkflowContainerWarning
	}

	return []tea.Msg{t.setState(key, state, detail)}
}

func (t *progressState) setState(
	key entryKey,
	state messages.WorkflowContainerState,
	detail string,
) messages.WorkflowContainerUpdated {
	t.entries[key].state = state

	return messages.WorkflowContainerUpdated{
		WorkflowName:  key.workflowName.String(),
		ContainerName: key.containerName,
		State:         state,
		Detail:        detail,
	}
}

func (t *progressState) findStep(key entryKey, stepID string) *stepState {
	entry, ok := t.entries[key]
	if !ok {
		return nil
	}

	for _, step := range entry.steps {
		if step.id == stepID {
			return step
		}
	}

	return nil
}

func (t *entryState) hasFailed() bool {
	return t.state == messages.WorkflowContainerFailed || t.state == messages.WorkflowContainerWarning
}

func (t *entryState) runningStep() *stepState {
	for _, step := range t.steps {
		if step.running {
			return step
		}
	}

	return nil
}

// stepName identifies a step by its name, or by its command on a single line.
func stepName(e *wf.StepStartedEvent) string {
	name := e.Name
	if name == "" {
		name = strings.Join(append([]string{e.Command}, e.Arguments...), " ")
	}

	runes := []rune(strings.Join(strings.Fields(name), " "))
	if len(runes) > maxStepNameLength {
		return string(runes[:maxStepNameLength-1]) + "…"
	}

	return string(runes)
}
