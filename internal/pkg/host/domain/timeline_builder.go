package domain

import (
	"cmp"
	"slices"
	"time"
)

type timelineBuilder struct {
	startedAt    time.Time
	containers   map[string]*containerRecord
	orchestrator orchestratorRecord
}

type orchestratorRecord struct {
	actions actionList
	errors  []string
}

// containerRecord is everything recorded for a container, including the workflows
// that are not shown.
type containerRecord struct {
	name      string
	fullName  string
	workflows []*workflowRecord
	actions   actionList
}

// actionList is the actions on one or more resources, in the order in which they began.
type actionList []ActionTimeline

type workflowRecord struct {
	name       string
	offset     time.Duration
	steps      []StepTimeline
	started    bool
	outcome    TimelineEntryKind // The kind of entry that ended it, or empty
	successful bool              // Set only if it was completed
	hasSteps   bool              // Set only if it was skipped
}

func newTimelineBuilder(entries []TimelineEntry) *timelineBuilder {
	return &timelineBuilder{
		startedAt:  findStartTime(entries),
		containers: make(map[string]*containerRecord),
	}
}

// findStartTime falls back to the first entry, in case the start of the command could
// not be recorded.
func findStartTime(entries []TimelineEntry) time.Time {
	for _, entry := range entries {
		if entry.Kind == RunStartedEntry {
			return entry.Time
		}
	}

	if len(entries) > 0 {
		return entries[0].Time
	}

	return time.Time{}
}

// add ignores entries that do not affect what is shown, including unknown kinds.
func (t *timelineBuilder) add(entry TimelineEntry) {
	offset := entry.Time.Sub(t.startedAt)

	switch entry.Kind {
	case WorkflowStartedEntry:
		t.findWorkflow(entry).start()

	case WorkflowCompletedEntry, WorkflowSkippedEntry, WorkflowTimedOutEntry, WorkflowConnectionLostEntry:
		t.findWorkflow(entry).end(entry)

	case StepStartedEntry:
		t.findWorkflow(entry).startStep(entry, offset)

	case StepCompletedEntry:
		t.findWorkflow(entry).completeStep(entry, offset)

	case ActionStartedEntry:
		t.findActions(entry).start(entry, offset)

	case ActionCompletedEntry:
		t.findActions(entry).end(entry, ActionDone, offset)

	case ActionFailedEntry:
		t.findActions(entry).end(entry, ActionFailed, offset)

	case OrchestratorFailedEntry:
		t.orchestrator.errors = append(t.orchestrator.errors, entry.Error)
	}
}

func (t *timelineBuilder) findContainer(entry TimelineEntry) *containerRecord {
	record, ok := t.containers[entry.FullContainerName]
	if !ok {
		record = &containerRecord{name: entry.Container, fullName: entry.FullContainerName}
		t.containers[entry.FullContainerName] = record
	}

	return record
}

// findActions returns the actions on the container that an entry is about or, if it is not
// about a container, those of the orchestrator.
func (t *timelineBuilder) findActions(entry TimelineEntry) *actionList {
	if entry.FullContainerName == "" {
		return &t.orchestrator.actions
	}

	return &t.findContainer(entry).actions
}

// findWorkflow returns the occurrence of a workflow that an entry belongs to, adding
// it if the entry is the first for that occurrence.
func (t *timelineBuilder) findWorkflow(entry TimelineEntry) *workflowRecord {
	container := t.findContainer(entry)
	workflow := container.latest(entry.Workflow)
	if workflow == nil || workflow.isRepeatedBy(entry.Kind) {
		workflow = &workflowRecord{name: entry.Workflow, offset: entry.Time.Sub(t.startedAt)}
		container.workflows = append(container.workflows, workflow)
	}

	return workflow
}

func (t *timelineBuilder) build() *Timeline {
	timeline := &Timeline{Orchestrator: t.orchestrator.build()}

	for _, container := range t.containers {
		containerTimeline := container.build()
		if len(containerTimeline.Workflows) > 0 || len(containerTimeline.Actions) > 0 {
			timeline.Containers = append(timeline.Containers, containerTimeline)
		}
	}

	slices.SortFunc(timeline.Containers, func(a, b ContainerTimeline) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.FullName, b.FullName))
	})

	return timeline
}

func (t *orchestratorRecord) build() OrchestratorTimeline {
	orchestrator := OrchestratorTimeline{Actions: t.actions, Errors: t.errors}

	switch {
	case len(t.errors) > 0:
		orchestrator.Status = ContainerFailed
	case len(t.actions) > 0:
		orchestrator.Status = t.actions.status()
	}

	return orchestrator
}

func (t *containerRecord) latest(workflowName string) *workflowRecord {
	for _, workflow := range slices.Backward(t.workflows) {
		if workflow.name == workflowName {
			return workflow
		}
	}

	return nil
}

func (t *containerRecord) build() ContainerTimeline {
	container := ContainerTimeline{Name: t.name, FullName: t.fullName, Actions: t.actions}

	for _, workflow := range t.workflows {
		if workflow.isShown() {
			container.Workflows = append(container.Workflows, workflow.build())
		}
	}

	container.Status = containerStatus(container.Workflows, t.actions)

	return container
}

func containerStatus(workflows []WorkflowTimeline, actions actionList) ContainerStatus {
	status := actions.status()
	if status == ContainerFailed {
		return status
	}

	for _, workflow := range workflows {
		switch workflow.Status {
		case WorkflowFailed, WorkflowTimedOut:
			return ContainerFailed
		case WorkflowIncomplete:
			status = ContainerIncomplete
		}
	}

	return status
}

// isRepeatedBy reports whether an entry of this kind begins a new occurrence, as when a
// container restarts during the command. A workflow that timed out before it started is
// not repeated, because the entry is then its own late start or skip.
func (t *workflowRecord) isRepeatedBy(kind TimelineEntryKind) bool {
	if kind != WorkflowStartedEntry && kind != WorkflowSkippedEntry {
		return false
	}

	if t.outcome == WorkflowTimedOutEntry && !t.started {
		return false
	}

	return t.outcome != ""
}

func (t *workflowRecord) start() {
	if t.outcome == "" {
		t.started = true
	}
}

// end keeps the first outcome. A workflow that loses its connection also times out
// later, and one that timed out can still complete.
func (t *workflowRecord) end(entry TimelineEntry) {
	if t.outcome != "" {
		return
	}

	t.outcome = entry.Kind
	t.successful = entry.Successful != nil && *entry.Successful
	t.hasSteps = entry.HasSteps != nil && *entry.HasSteps
}

func (t *workflowRecord) startStep(entry TimelineEntry, offset time.Duration) {
	t.steps = append(t.steps, StepTimeline{
		ID:               entry.StepID,
		Name:             entry.Name,
		Command:          entry.Command,
		Arguments:        entry.Arguments,
		WorkingDirectory: entry.WorkingDirectory,
		Offset:           offset,
	})
}

func (t *workflowRecord) completeStep(entry TimelineEntry, offset time.Duration) {
	for i := range t.steps {
		step := &t.steps[i]
		if step.ID != entry.StepID {
			continue
		}

		step.Finished = true
		step.Duration = offset - step.Offset

		if entry.ExitCode != nil {
			step.ExitCode = *entry.ExitCode
		}
	}
}

// isShown leaves out workflows for which the service defines no steps, unless
// something went wrong. Every container reports every workflow, so there are many.
func (t *workflowRecord) isShown() bool {
	switch t.outcome {
	case WorkflowTimedOutEntry, WorkflowConnectionLostEntry:
		return true
	case WorkflowSkippedEntry:
		return t.hasSteps || len(t.steps) > 0
	default:
		return len(t.steps) > 0
	}
}

func (t *workflowRecord) build() WorkflowTimeline {
	return WorkflowTimeline{
		Name:   t.name,
		Status: t.status(),
		Offset: t.offset,
		Steps:  t.steps,
	}
}

func (t *workflowRecord) status() WorkflowStatus {
	switch t.outcome {
	case WorkflowCompletedEntry:
		if t.successful {
			return WorkflowSucceeded
		}

		return WorkflowFailed
	case WorkflowConnectionLostEntry:
		return WorkflowFailed
	case WorkflowSkippedEntry:
		return WorkflowSkipped
	case WorkflowTimedOutEntry:
		return WorkflowTimedOut
	default:
		return WorkflowIncomplete
	}
}

// start adds an action, unless it is already in progress.
func (t *actionList) start(entry TimelineEntry, offset time.Duration) {
	if latest := t.latest(entry); latest != nil && latest.Status == ActionInProgress {
		return
	}

	t.add(entry, ActionInProgress, offset)
}

// end sets the outcome of the latest matching action. An entry that does not name the
// action ends the one in progress, and is ignored if there is none.
func (t *actionList) end(entry TimelineEntry, status ActionStatus, offset time.Duration) {
	latest := t.latest(entry)

	switch {
	case latest != nil && latest.Status == ActionInProgress:
		latest.Status = status
	case latest == nil && entry.Action != "":
		t.add(entry, status, offset)
	}
}

func (t *actionList) add(entry TimelineEntry, status ActionStatus, offset time.Duration) {
	*t = append(*t, ActionTimeline{
		ResourceType: entry.ResourceType,
		Resource:     entry.Resource,
		Action:       entry.Action,
		Status:       status,
		Offset:       offset,
	})
}

// latest returns the latest action that an entry can be about, or nil if there is none.
func (t *actionList) latest(entry TimelineEntry) *ActionTimeline {
	for i := range slices.Backward(*t) {
		action := &(*t)[i]
		if action.ResourceType != entry.ResourceType || action.Resource != entry.Resource {
			continue
		}

		if action.Action == entry.Action || (entry.Action == "" && action.Status == ActionInProgress) {
			return action
		}
	}

	return nil
}

func (t *actionList) status() ContainerStatus {
	status := ContainerSucceeded

	for _, action := range *t {
		switch action.Status {
		case ActionFailed:
			return ContainerFailed
		case ActionInProgress:
			status = ContainerIncomplete
		}
	}

	return status
}
