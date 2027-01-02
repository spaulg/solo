package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
)

func TestTimelineTestSuite(t *testing.T) {
	suite.Run(t, new(TimelineTestSuite))
}

type TimelineTestSuite struct {
	suite.Suite

	startedAt time.Time
	entries   []TimelineEntry
}

func (t *TimelineTestSuite) SetupTest() {
	t.startedAt = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	t.entries = nil
}

// record adds an entry for a container, at a time since the start of the command.
func (t *TimelineTestSuite) record(
	offset time.Duration,
	kind TimelineEntryKind,
	container string,
	workflow string,
) *TimelineEntry {
	t.entries = append(t.entries, TimelineEntry{
		Time:              t.startedAt.Add(offset),
		Kind:              kind,
		Container:         container,
		FullContainerName: "test_project-" + container,
		Workflow:          workflow,
	})

	return &t.entries[len(t.entries)-1]
}

func (t *TimelineTestSuite) recordCompleted(offset time.Duration, container string, workflow string, successful bool) {
	t.record(offset, WorkflowCompletedEntry, container, workflow).Successful = &successful
}

func (t *TimelineTestSuite) recordSkipped(offset time.Duration, container string, workflow string, hasSteps bool) {
	t.record(offset, WorkflowSkippedEntry, container, workflow).HasSteps = &hasSteps
}

func (t *TimelineTestSuite) recordStepStarted(offset time.Duration, container string, workflow string, stepID string) {
	t.record(offset, StepStartedEntry, container, workflow).StepID = stepID
}

func (t *TimelineTestSuite) recordStepCompleted(
	offset time.Duration,
	container string,
	workflow string,
	stepID string,
	exitCode uint8,
) {
	entry := t.record(offset, StepCompletedEntry, container, workflow)
	entry.StepID = stepID
	entry.ExitCode = &exitCode
}

// recordWorkflow records a workflow that runs one step, which takes a second.
func (t *TimelineTestSuite) recordWorkflow(offset time.Duration, container string, workflow string, exitCode uint8) {
	stepID := container + "-" + workflow

	t.record(offset, WorkflowStartedEntry, container, workflow)
	t.recordStepStarted(offset, container, workflow, stepID)
	t.recordStepCompleted(offset+time.Second, container, workflow, stepID, exitCode)
	t.recordCompleted(offset+time.Second, container, workflow, exitCode == 0)
}

func (t *TimelineTestSuite) containerNames() []string {
	names := make([]string, 0)
	for _, container := range NewTimeline(t.startedAt, t.entries).Containers {
		names = append(names, container.Name)
	}

	return names
}

// container returns the only container in the timeline.
func (t *TimelineTestSuite) container() ContainerTimeline {
	timeline := NewTimeline(t.startedAt, t.entries)
	t.Require().Len(timeline.Containers, 1)

	return timeline.Containers[0]
}

// workflow returns the only workflow of the only container in the timeline.
func (t *TimelineTestSuite) workflow() WorkflowTimeline {
	container := t.container()
	t.Require().Len(container.Workflows, 1)

	return container.Workflows[0]
}

func (t *TimelineTestSuite) workflowNames() []string {
	names := make([]string, 0)
	for _, workflow := range t.container().Workflows {
		names = append(names, workflow.Name)
	}

	return names
}

func (t *TimelineTestSuite) TestNewTimeline_WithoutEntries() {
	t.Empty(NewTimeline(t.startedAt, nil).Containers)
}

// offsetWithoutStartTime returns the offset of the only workflow when the start time is not known.
func (t *TimelineTestSuite) offsetWithoutStartTime() time.Duration {
	timeline := NewTimeline(time.Time{}, t.entries)
	t.Require().Len(timeline.Containers, 1)
	t.Require().Len(timeline.Containers[0].Workflows, 1)

	return timeline.Containers[0].Workflows[0].Offset
}

func (t *TimelineTestSuite) TestNewTimeline_MeasuresFromStartTime() {
	t.recordWorkflow(3*time.Second, "php-1", "pre_execute_container", 0)

	t.Equal(3*time.Second, t.workflow().Offset)
}

func (t *TimelineTestSuite) TestNewTimeline_WithoutStartTimeOrEntryUsesFirstEntry() {
	t.recordWorkflow(3*time.Second, "php-1", "pre_execute_container", 0)

	t.Zero(t.offsetWithoutStartTime())
}

func (t *TimelineTestSuite) TestNewTimeline_ListsEachReplica() {
	t.recordWorkflow(time.Second, "php-2", "pre_execute_container", 0)
	t.recordWorkflow(time.Second, "nginx-1", "pre_execute_container", 0)
	t.recordWorkflow(time.Second, "php-3", "pre_execute_container", 0)
	t.recordWorkflow(time.Second, "php-1", "pre_execute_container", 0)

	t.Require().Equal([]string{"nginx-1", "php-1", "php-2", "php-3"}, t.containerNames())
	t.Equal("test_project-nginx-1", NewTimeline(t.startedAt, t.entries).Containers[0].FullName)
}

func (t *TimelineTestSuite) TestNewTimeline_LeavesOutContainerWithoutShownWorkflows() {
	t.recordWorkflow(time.Second, "php-1", "pre_execute_container", 0)
	t.record(time.Second, WorkflowStartedEntry, "redis-1", "pre_execute_container")
	t.recordCompleted(2*time.Second, "redis-1", "pre_execute_container", true)

	t.Equal([]string{"php-1"}, t.containerNames())
}

func (t *TimelineTestSuite) TestNewTimeline_ListsRecreatedContainerOnce() {
	t.recordWorkflow(time.Second, "php-1", "pre_destroy_container", 0)
	t.recordWorkflow(10*time.Second, "php-1", "pre_execute_container", 0)

	t.Equal([]string{"pre_destroy_container", "pre_execute_container"}, t.workflowNames())
}

func (t *TimelineTestSuite) TestNewTimeline_KeepsWorkflowsInOrder() {
	t.recordWorkflow(time.Second, "php-1", "pre_execute_service", 0)
	t.recordWorkflow(3*time.Second, "php-1", "pre_execute_container", 0)
	t.recordWorkflow(5*time.Second, "php-1", "post_execute_container", 0)

	t.Equal([]string{"pre_execute_service", "pre_execute_container", "post_execute_container"}, t.workflowNames())
}

func (t *TimelineTestSuite) TestNewTimeline_Steps() {
	t.record(12*time.Second, WorkflowStartedEntry, "php-1", "pre_execute_container")

	first := t.record(12300*time.Millisecond, StepStartedEntry, "php-1", "pre_execute_container")
	first.StepID = "step-b"
	first.Name = "Clear project cache"
	first.Command = "rm"
	first.Arguments = []string{"-rf", "var/cache"}
	first.WorkingDirectory = "/var/www/project"
	t.recordStepCompleted(12500*time.Millisecond, "php-1", "pre_execute_container", "step-b", 0)

	t.recordStepStarted(13*time.Second, "php-1", "pre_execute_container", "step-a")
	t.recordStepCompleted(15*time.Second, "php-1", "pre_execute_container", "step-a", 3)
	t.recordCompleted(15*time.Second, "php-1", "pre_execute_container", false)

	workflow := t.workflow()
	t.Equal(12*time.Second, workflow.Offset)
	t.Equal([]StepTimeline{
		{
			ID:               "step-b",
			Name:             "Clear project cache",
			Command:          "rm",
			Arguments:        []string{"-rf", "var/cache"},
			WorkingDirectory: "/var/www/project",
			Offset:           12300 * time.Millisecond,
			Finished:         true,
			ExitCode:         0,
			Duration:         200 * time.Millisecond,
		},
		{
			ID:       "step-a",
			Offset:   13 * time.Second,
			Finished: true,
			ExitCode: 3,
			Duration: 2 * time.Second,
		},
	}, workflow.Steps)
}

func (t *TimelineTestSuite) TestNewTimeline_ShowsOnlyWorkflowsWithSteps() {
	t.recordSkipped(time.Second, "php-1", "first_pre_execute_container", false)
	t.recordSkipped(2*time.Second, "php-1", "first_pre_execute_service", false)
	t.recordWorkflow(3*time.Second, "php-1", "pre_execute_container", 0)
	t.record(5*time.Second, WorkflowStartedEntry, "php-1", "pre_execute_service")
	t.recordCompleted(5*time.Second, "php-1", "pre_execute_service", true)

	t.Equal([]string{"pre_execute_container"}, t.workflowNames())
}

func (t *TimelineTestSuite) TestNewTimeline_ShowsSkippedWorkflowWithSteps() {
	t.recordSkipped(4*time.Second, "php-2", "first_pre_execute_service", true)

	workflow := t.workflow()
	t.Equal("first_pre_execute_service", workflow.Name)
	t.Equal(4*time.Second, workflow.Offset)
	t.Empty(workflow.Steps)
}

func (t *TimelineTestSuite) TestNewTimeline_ShowsTimedOutWorkflowWithoutSteps() {
	t.record(time.Minute, WorkflowTimedOutEntry, "php-1", "first_pre_execute_container")

	workflow := t.workflow()
	t.Equal("first_pre_execute_container", workflow.Name)
	t.Equal(time.Minute, workflow.Offset)
	t.Empty(workflow.Steps)
}

func (t *TimelineTestSuite) TestNewTimeline_ShowsLostConnectionWithoutSteps() {
	t.record(time.Second, WorkflowStartedEntry, "php-1", "pre_execute_container")
	t.record(2*time.Second, WorkflowConnectionLostEntry, "php-1", "pre_execute_container")

	workflow := t.workflow()
	t.Equal("pre_execute_container", workflow.Name)
	t.Equal(time.Second, workflow.Offset)
}

func (t *TimelineTestSuite) TestNewTimeline_WorkflowSucceeded() {
	t.recordWorkflow(time.Second, "php-1", "pre_execute_container", 0)

	t.Equal(WorkflowSucceeded, t.workflow().Status)
	t.Equal(ContainerSucceeded, t.container().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_WorkflowFailed() {
	t.recordWorkflow(time.Second, "php-1", "pre_execute_container", 1)

	t.Equal(WorkflowFailed, t.workflow().Status)
	t.Equal(ContainerFailed, t.container().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_WorkflowSkipped() {
	t.recordSkipped(time.Second, "php-1", "first_pre_execute_service", true)

	t.Equal(WorkflowSkipped, t.workflow().Status)
	t.Equal(ContainerSucceeded, t.container().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_WorkflowTimedOut() {
	t.record(time.Second, WorkflowStartedEntry, "php-1", "pre_execute_container")
	t.recordStepStarted(time.Second, "php-1", "pre_execute_container", "12345")
	t.record(time.Minute, WorkflowTimedOutEntry, "php-1", "pre_execute_container")

	t.Equal(WorkflowTimedOut, t.workflow().Status)
	t.Equal(time.Second, t.workflow().Offset)
	t.Equal(ContainerFailed, t.container().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_WorkflowIncomplete() {
	t.record(time.Second, WorkflowStartedEntry, "php-1", "pre_execute_container")
	t.recordStepStarted(2*time.Second, "php-1", "pre_execute_container", "12345")

	t.Equal(WorkflowIncomplete, t.workflow().Status)
	t.Equal([]StepTimeline{{ID: "12345", Offset: 2 * time.Second}}, t.workflow().Steps)
	t.Equal(ContainerIncomplete, t.container().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_TimedOutTakesPrecedenceOverIncomplete() {
	t.record(time.Second, WorkflowStartedEntry, "php-1", "pre_execute_container")
	t.recordStepStarted(time.Second, "php-1", "pre_execute_container", "12345")
	t.record(time.Minute, WorkflowTimedOutEntry, "php-1", "pre_execute_service")

	t.Equal(ContainerFailed, t.container().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_IncompleteTakesPrecedenceOverSucceeded() {
	t.record(time.Second, WorkflowStartedEntry, "php-1", "pre_execute_container")
	t.recordStepStarted(time.Second, "php-1", "pre_execute_container", "12345")
	t.recordWorkflow(2*time.Second, "php-1", "pre_execute_service", 0)

	t.Equal(ContainerIncomplete, t.container().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_ContainerStatusIgnoresWorkflowsNotShown() {
	t.recordWorkflow(time.Second, "php-1", "pre_execute_container", 0)
	t.record(2*time.Second, WorkflowStartedEntry, "php-1", "pre_execute_service")

	t.Equal(ContainerSucceeded, t.container().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_FailedWorkflowInSuccessfulCommand() {
	t.recordWorkflow(time.Second, "php-1", "pre_stop_container", 1)

	successful := true
	t.entries = append(t.entries, TimelineEntry{
		Time:       t.startedAt.Add(5 * time.Second),
		Kind:       RunCompletedEntry,
		Successful: &successful,
	})

	t.Equal(ContainerFailed, t.container().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_LostConnectionStaysFailedAfterTimeout() {
	t.record(time.Second, WorkflowStartedEntry, "php-1", "pre_execute_container")
	t.recordStepStarted(time.Second, "php-1", "pre_execute_container", "12345")
	t.record(2*time.Second, WorkflowConnectionLostEntry, "php-1", "pre_execute_container")
	t.Equal(WorkflowFailed, t.workflow().Status)

	t.record(time.Minute, WorkflowTimedOutEntry, "php-1", "pre_execute_container")
	t.Equal(WorkflowFailed, t.workflow().Status)
	t.Equal(ContainerFailed, t.container().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_CompletionAfterTimeoutStaysTimedOut() {
	t.record(time.Second, WorkflowStartedEntry, "php-1", "pre_execute_container")
	t.recordStepStarted(time.Second, "php-1", "pre_execute_container", "12345")
	t.record(time.Minute, WorkflowTimedOutEntry, "php-1", "pre_execute_container")
	t.recordStepCompleted(61*time.Second, "php-1", "pre_execute_container", "12345", 0)
	t.recordCompleted(61*time.Second, "php-1", "pre_execute_container", true)

	workflow := t.workflow()
	t.Equal(WorkflowTimedOut, workflow.Status)
	t.Require().Len(workflow.Steps, 1)
	t.True(workflow.Steps[0].Finished)
}

func (t *TimelineTestSuite) TestNewTimeline_LateStartStaysTimedOut() {
	t.record(time.Minute, WorkflowTimedOutEntry, "php-1", "pre_execute_container")
	t.recordWorkflow(61*time.Second, "php-1", "pre_execute_container", 0)

	workflow := t.workflow()
	t.Equal(WorkflowTimedOut, workflow.Status)
	t.Equal(time.Minute, workflow.Offset)
	t.Len(workflow.Steps, 1)
}

func (t *TimelineTestSuite) TestNewTimeline_LateSkipStaysTimedOut() {
	t.record(time.Minute, WorkflowTimedOutEntry, "php-1", "first_pre_execute_service")
	t.recordSkipped(61*time.Second, "php-1", "first_pre_execute_service", true)

	t.Equal(WorkflowTimedOut, t.workflow().Status)
}

func (t *TimelineTestSuite) TestNewTimeline_RepeatedWorkflowInRestartedContainer() {
	t.recordWorkflow(time.Second, "php-1", "pre_execute_container", 1)
	t.recordWorkflow(10*time.Second, "php-1", "pre_execute_container", 0)

	container := t.container()
	t.Require().Len(container.Workflows, 2)

	t.Equal(WorkflowFailed, container.Workflows[0].Status)
	t.Equal(time.Second, container.Workflows[0].Offset)
	t.Len(container.Workflows[0].Steps, 1)

	t.Equal(WorkflowSucceeded, container.Workflows[1].Status)
	t.Equal(10*time.Second, container.Workflows[1].Offset)
	t.Len(container.Workflows[1].Steps, 1)
}

func (t *TimelineTestSuite) TestNewTimeline_SkippedInRestartedContainer() {
	t.recordWorkflow(time.Second, "php-1", "first_pre_execute_container", 0)
	t.recordSkipped(10*time.Second, "php-1", "first_pre_execute_container", true)

	container := t.container()
	t.Require().Len(container.Workflows, 2)
	t.Equal(WorkflowSucceeded, container.Workflows[0].Status)
	t.Equal(WorkflowSkipped, container.Workflows[1].Status)
}

func (t *TimelineTestSuite) TestNewTimeline_IgnoresUnknownKinds() {
	t.recordWorkflow(time.Second, "php-1", "pre_execute_container", 0)
	expected := NewTimeline(t.startedAt, t.entries)

	t.record(3*time.Second, "mock_unknown_kind", "php-1", "pre_execute_container")
	t.record(3*time.Second, "mock_unknown_kind", "redis-1", "pre_execute_container")

	t.Equal(expected, NewTimeline(t.startedAt, t.entries))
}
