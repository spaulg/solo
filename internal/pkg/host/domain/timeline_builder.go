package domain

import (
	"cmp"
	"slices"
	"time"
)

type timelineBuilder struct {
	startedAt  time.Time
	containers map[string]*containerRecord
}

// containerRecord is everything recorded for a container, including the workflows
// that are not shown.
type containerRecord struct {
	name      string
	fullName  string
	workflows []*workflowRecord
}

type workflowRecord struct {
	name       string
	offset     time.Duration
	steps      []StepTimeline
	started    bool
	outcome    TimelineEntryKind // The kind of entry that ended it, or empty
	successful bool              // Set only if it was completed
	hasSteps   bool              // Set only if it was skipped
}

func newTimelineBuilder(startedAt time.Time, entries []TimelineEntry) *timelineBuilder {
	if startedAt.IsZero() {
		startedAt = findStartTime(entries)
	}

	return &timelineBuilder{
		startedAt:  startedAt,
		containers: make(map[string]*containerRecord),
	}
}

// findStartTime is for commands recorded before the start time was saved with the command.
// The first entry of those was written as the command started.
func findStartTime(entries []TimelineEntry) time.Time {
	if len(entries) > 0 {
		return entries[0].Time
	}

	return time.Time{}
}

// add ignores entries that are not about a workflow, including unknown kinds.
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
	}
}

// findWorkflow returns the occurrence of a workflow that an entry belongs to, adding
// it if the entry is the first for that occurrence.
func (t *timelineBuilder) findWorkflow(entry TimelineEntry) *workflowRecord {
	container, ok := t.containers[entry.FullContainerName]
	if !ok {
		container = &containerRecord{name: entry.Container, fullName: entry.FullContainerName}
		t.containers[entry.FullContainerName] = container
	}

	workflow := container.latest(entry.Workflow)
	if workflow == nil || workflow.isRepeatedBy(entry.Kind) {
		workflow = &workflowRecord{name: entry.Workflow, offset: entry.Time.Sub(t.startedAt)}
		container.workflows = append(container.workflows, workflow)
	}

	return workflow
}

func (t *timelineBuilder) build() *Timeline {
	timeline := &Timeline{}

	for _, container := range t.containers {
		if containerTimeline := container.build(); len(containerTimeline.Workflows) > 0 {
			timeline.Containers = append(timeline.Containers, containerTimeline)
		}
	}

	slices.SortFunc(timeline.Containers, func(a, b ContainerTimeline) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.FullName, b.FullName))
	})

	return timeline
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
	container := ContainerTimeline{Name: t.name, FullName: t.fullName}

	for _, workflow := range t.workflows {
		if workflow.isShown() {
			container.Workflows = append(container.Workflows, workflow.build())
		}
	}

	container.Status = containerStatus(container.Workflows)

	return container
}

func containerStatus(workflows []WorkflowTimeline) ContainerStatus {
	status := ContainerSucceeded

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
