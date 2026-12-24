package workflow_progress

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/suite"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
)

func TestProgressStateTestSuite(t *testing.T) {
	suite.Run(t, new(ProgressStateTestSuite))
}

type ProgressStateTestSuite struct {
	suite.Suite

	state *progressState
}

func (t *ProgressStateTestSuite) SetupTest() {
	t.state = newProgressState("test")
}

func workflowEvent(containerName string, workflowName workflowcommon.WorkflowName) wf.BaseWorkflowEvent {
	return wf.BaseWorkflowEvent{
		ContainerName:     containerName,
		FullContainerName: "test-" + containerName,
		WorkflowName:      workflowName,
	}
}

func awaited(containerNames ...string) *wf.ContainersAwaitedEvent {
	event := &wf.ContainersAwaitedEvent{}
	for _, containerName := range containerNames {
		event.FullContainerNames = append(event.FullContainerNames, "test-"+containerName)
	}

	return event
}

func stepStarted(containerName string, workflowName workflowcommon.WorkflowName, stepID string) *wf.StepStartedEvent {
	return &wf.StepStartedEvent{
		BaseWorkflowEvent: workflowEvent(containerName, workflowName),
		StepID:            stepID,
		Command:           "run",
		Arguments:         []string{stepID},
		Cwd:               "/app",
	}
}

func stepOutput(containerName string, workflowName workflowcommon.WorkflowName, stepID string, stdout string) *wf.StepOutputEvent {
	return &wf.StepOutputEvent{
		BaseWorkflowEvent: workflowEvent(containerName, workflowName),
		StepID:            stepID,
		Stdout:            stdout,
	}
}

func stepComplete(containerName string, workflowName workflowcommon.WorkflowName, stepID string, exitCode uint8) *wf.StepCompleteEvent {
	return &wf.StepCompleteEvent{
		BaseWorkflowEvent: workflowEvent(containerName, workflowName),
		StepID:            stepID,
		Command:           "run",
		Arguments:         []string{stepID},
		Cwd:               "/app",
		ExitCode:          exitCode,
	}
}

func workflowComplete(containerName string, workflowName workflowcommon.WorkflowName, successful bool) *wf.CompleteEvent {
	return &wf.CompleteEvent{
		BaseWorkflowEvent: workflowEvent(containerName, workflowName),
		Successful:        successful,
	}
}

func workflowTimeout(containerName string, workflowName workflowcommon.WorkflowName) *wf.TimeoutEvent {
	return &wf.TimeoutEvent{FullContainerName: "test-" + containerName, WorkflowName: workflowName}
}

func containerUpdated(
	containerName string,
	workflowName workflowcommon.WorkflowName,
	state messages.WorkflowContainerState,
	detail string,
) messages.WorkflowContainerUpdated {
	return messages.WorkflowContainerUpdated{
		WorkflowName:  workflowName.String(),
		ContainerName: containerName,
		State:         state,
		Detail:        detail,
	}
}

func (t *ProgressStateTestSuite) apply(events ...any) []tea.Msg {
	var msgs []tea.Msg
	for _, event := range events {
		msgs = append(msgs, t.state.apply(event)...)
	}

	return msgs
}

// lastUpdate returns the last change to an entry.
func (t *ProgressStateTestSuite) lastUpdate(msgs []tea.Msg) messages.WorkflowContainerUpdated {
	var last messages.WorkflowContainerUpdated
	for _, msg := range msgs {
		if updated, ok := msg.(messages.WorkflowContainerUpdated); ok {
			last = updated
		}
	}

	return last
}

func (t *ProgressStateTestSuite) TestWaitingContainers() {
	t.Equal(
		[]tea.Msg{messages.WaitingContainersChanged{ContainerNames: []string{"php-1", "web-1"}}},
		t.apply(awaited("php-1", "web-1")),
	)

	started := &wf.StartedEvent{BaseWorkflowEvent: workflowEvent("php-1", workflowcommon.PreStartContainer)}
	t.Equal([]tea.Msg{messages.WaitingContainersChanged{ContainerNames: []string{"web-1"}}}, t.apply(started))

	// Reporting in again changes nothing
	t.Empty(t.apply(started))
}

func (t *ProgressStateTestSuite) TestContainersWaitAgainForSecondPart() {
	t.apply(awaited("php-1"), stepStarted("php-1", workflowcommon.PreStopContainer, "A"))

	t.Equal(
		[]tea.Msg{messages.WaitingContainersChanged{ContainerNames: []string{"php-1"}}},
		t.apply(awaited("php-1")),
	)
}

func (t *ProgressStateTestSuite) TestSkippedAndEmptyWorkflowsHaveNoEntry() {
	t.Empty(t.apply(
		&wf.SkippedEvent{BaseWorkflowEvent: workflowEvent("php-1", workflowcommon.PreStartService), Successful: true},
		&wf.StartedEvent{BaseWorkflowEvent: workflowEvent("php-1", workflowcommon.PreStartContainer)},
		workflowComplete("php-1", workflowcommon.PreStartContainer, true),
	))
}

func (t *ProgressStateTestSuite) TestStepsAndOutput() {
	exitCode := uint8(0)
	step := messages.WorkflowStepUpdated{
		WorkflowName:     "pre_start_container",
		ContainerName:    "php-1",
		StepID:           "A",
		Command:          "run",
		Arguments:        []string{"A"},
		WorkingDirectory: "/app",
	}
	finishedStep := step
	finishedStep.ExitCode = &exitCode

	output := func(offset int64, text string) messages.WorkflowStepOutput {
		return messages.WorkflowStepOutput{
			WorkflowName: "pre_start_container", ContainerName: "php-1", StepID: "A", Offset: offset, Output: text,
		}
	}

	t.Equal([]tea.Msg{
		containerUpdated("php-1", workflowcommon.PreStartContainer, messages.WorkflowContainerRunning, ""),
		step,
		output(0, "one\n"),
		output(4, "errtwo✓"),
		output(13, "three"),
		finishedStep,
		containerUpdated("php-1", workflowcommon.PreStartContainer, messages.WorkflowContainerSucceeded, ""),
	}, t.apply(
		stepStarted("php-1", workflowcommon.PreStartContainer, "A"),
		stepOutput("php-1", workflowcommon.PreStartContainer, "A", "one\n"),
		// Recorded in the same order: stderr, then stdout
		&wf.StepOutputEvent{
			BaseWorkflowEvent: workflowEvent("php-1", workflowcommon.PreStartContainer),
			StepID:            "A", Stderr: "err", Stdout: "two✓",
		},
		stepOutput("php-1", workflowcommon.PreStartContainer, "A", ""),
		stepOutput("php-1", workflowcommon.PreStartContainer, "A", "three"),
		stepComplete("php-1", workflowcommon.PreStartContainer, "A", 0),
		workflowComplete("php-1", workflowcommon.PreStartContainer, true),
	))
}

func (t *ProgressStateTestSuite) TestFailedStep() {
	msgs := t.apply(
		stepStarted("php-1", workflowcommon.PreStartContainer, "A"),
		stepComplete("php-1", workflowcommon.PreStartContainer, "A", 2),
		workflowComplete("php-1", workflowcommon.PreStartContainer, false),
	)

	t.Equal(
		containerUpdated("php-1", workflowcommon.PreStartContainer, messages.WorkflowContainerFailed, "exit 2"),
		t.lastUpdate(msgs),
	)
}

func (t *ProgressStateTestSuite) TestReplicasHaveTheirOwnState() {
	workflowName := workflowcommon.FirstPreStartContainer

	t.apply(stepStarted("php-1", workflowName, "A"), stepStarted("php-2", workflowName, "B"), stepStarted("php-3", workflowName, "C"))

	t.Equal(containerUpdated("php-2", workflowName, messages.WorkflowContainerFailed, "exit 1"),
		t.lastUpdate(t.apply(stepComplete("php-2", workflowName, "B", 1))))
	t.Equal(containerUpdated("php-3", workflowName, messages.WorkflowContainerSucceeded, ""),
		t.lastUpdate(t.apply(stepComplete("php-3", workflowName, "C", 0), workflowComplete("php-3", workflowName, true))))

	// The first is still running, and still reports output
	t.Len(t.apply(stepOutput("php-1", workflowName, "A", "busy")), 1)
}

func (t *ProgressStateTestSuite) TestTimeout() {
	t.apply(awaited("php-1"), stepStarted("php-1", workflowcommon.PreStartContainer, "A"))

	expected := containerUpdated("php-1", workflowcommon.PreStartContainer, messages.WorkflowContainerFailed, "timed out")
	t.Equal([]tea.Msg{expected}, t.apply(workflowTimeout("php-1", workflowcommon.PreStartContainer)))

	// Finishing late does not change the result
	late := t.apply(
		stepComplete("php-1", workflowcommon.PreStartContainer, "A", 0),
		workflowComplete("php-1", workflowcommon.PreStartContainer, true),
	)
	t.Zero(t.lastUpdate(late))
}

func (t *ProgressStateTestSuite) TestTimeoutBeforeReportingIn() {
	t.apply(awaited("php-1"))

	t.Equal([]tea.Msg{
		messages.WaitingContainersChanged{ContainerNames: []string{}},
		containerUpdated("php-1", workflowcommon.FirstPreStartContainer, messages.WorkflowContainerFailed, "timed out"),
	}, t.apply(workflowTimeout("php-1", workflowcommon.FirstPreStartContainer)))
}

func (t *ProgressStateTestSuite) TestErrorIsNotReplacedByTimeout() {
	msgs := t.apply(
		stepStarted("php-1", workflowcommon.PreStartContainer, "A"),
		&wf.ErrorEvent{BaseWorkflowEvent: workflowEvent("php-1", workflowcommon.PreStartContainer), Err: errors.New("lost connection")},
		workflowTimeout("php-1", workflowcommon.PreStartContainer),
	)

	t.Equal(
		containerUpdated("php-1", workflowcommon.PreStartContainer, messages.WorkflowContainerFailed, "error"),
		t.lastUpdate(msgs),
	)
}

func (t *ProgressStateTestSuite) TestStopAndDestroyFailuresAreWarnings() {
	t.Equal(
		containerUpdated("php-1", workflowcommon.PreStopContainer, messages.WorkflowContainerWarning, "exit 1"),
		t.lastUpdate(t.apply(
			stepStarted("php-1", workflowcommon.PreStopContainer, "A"),
			stepComplete("php-1", workflowcommon.PreStopContainer, "A", 1),
			workflowComplete("php-1", workflowcommon.PreStopContainer, false),
		)),
	)

	t.Equal(
		containerUpdated("php-1", workflowcommon.PreDestroyContainer, messages.WorkflowContainerWarning, "timed out"),
		t.lastUpdate(t.apply(workflowTimeout("php-1", workflowcommon.PreDestroyContainer))),
	)
}
