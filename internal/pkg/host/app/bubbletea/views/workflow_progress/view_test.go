package workflow_progress

import (
	"errors"
	"log/slog"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/suite"

	progress2 "github.com/spaulg/solo/internal/pkg/common/domain/container/progress"
	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/audit"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/models/execution_event_overview"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/subscribers"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
	"github.com/spaulg/solo/internal/pkg/host/infra/container/progress"
	"github.com/spaulg/solo/internal/pkg/host/infra/repository"
	"github.com/spaulg/solo/test/mocks/host/domain/compose"
)

const width = 140
const height = 30
const headingHeight = 1

const rootMessage = "Select a container to view its timeline"
const noWorkflowsMessage = "No workflows ran for this command"

func TestViewTestSuite(t *testing.T) {
	suite.Run(t, new(ViewTestSuite))
}

type ViewTestSuite struct {
	suite.Suite

	// now is the time given by the clock, and of the start of the command
	now       time.Time
	view      tea.Model
	forwarder *subscribers.EventForwarder
}

func (t *ViewTestSuite) SetupTest() {
	t.now = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	t.forwarder = subscribers.NewEventForwarder(t.send)
	t.newView(func() error { return nil })
}

func (t *ViewTestSuite) newView(command func() error) {
	t.view = NewView("Docker", command, func() time.Time { return t.now })
	t.send(tea.WindowSizeMsg{Width: width, Height: height})
}

// send sends a message to the view, followed by those it causes.
func (t *ViewTestSuite) send(msg tea.Msg) {
	t.view = t.sendTo(t.view, msg)
}

func (t *ViewTestSuite) sendTo(model tea.Model, msg tea.Msg) tea.Model {
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, cmd := range batch {
			model = t.sendTo(model, cmd())
		}

		return model
	}

	model, cmd := model.Update(msg)
	if cmd == nil {
		return model
	}

	return t.sendTo(model, cmd())
}

// sequenceOf returns the commands of a message made by tea.Sequence, whose type is private.
func sequenceOf(msg tea.Msg) ([]tea.Cmd, bool) {
	value := reflect.ValueOf(msg)
	commandsType := reflect.TypeFor[[]tea.Cmd]()
	if !value.IsValid() || value.Kind() != reflect.Slice || !value.CanConvert(commandsType) {
		return nil, false
	}

	return value.Convert(commandsType).Interface().([]tea.Cmd), true
}

// initCommands returns the commands that the view starts with, in order.
func (t *ViewTestSuite) initCommands() []tea.Cmd {
	cmd := t.view.Init()
	t.Require().NotNil(cmd)
	cmds, ok := sequenceOf(cmd())
	t.Require().True(ok)

	return cmds
}

// run runs the command given to the view.
func (t *ViewTestSuite) run() {
	for _, cmd := range t.initCommands() {
		// The command can send messages, so finish it before the view is used
		msg := cmd()
		t.send(msg)
	}
}

// pressInterrupt returns the message that Ctrl+C causes.
func (t *ViewTestSuite) pressInterrupt() tea.Msg {
	_, cmd := t.view.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	t.Require().NotNil(cmd)

	return cmd()
}

// start sends the start of the command, from which times are measured.
func (t *ViewTestSuite) start() {
	t.send(messages.TimelineEntryReceived{
		Entry: domain.TimelineEntry{Time: t.now, Kind: domain.RunStartedEntry},
	})
}

func (t *ViewTestSuite) content() string {
	return ansi.Strip(t.view.View().Content)
}

func (t *ViewTestSuite) press(code rune) string {
	t.send(tea.KeyPressMsg{Code: code})

	return t.content()
}

// newBaseEvent returns the details of an event some seconds after the command started.
func (t *ViewTestSuite) newBaseEvent(
	container string,
	workflow workflowcommon.WorkflowName,
	seconds int,
) wf.BaseWorkflowEvent {
	return wf.BaseWorkflowEvent{
		OccurredAt:        t.now.Add(time.Duration(seconds) * time.Second),
		ServiceName:       strings.Split(container, "-")[0],
		ContainerName:     container,
		FullContainerName: "test_project-" + container,
		WorkflowName:      workflow,
	}
}

func (t *ViewTestSuite) newProgressEvent(
	entityType progress2.ProgressEntityTypeName,
	name string,
	action progress2.ComposeProgressAction,
	status progress2.ComposeProgressStatus,
	seconds int,
) *progress.ComposeProgressEvent {
	return &progress.ComposeProgressEvent{
		OccurredAt:        t.now.Add(time.Duration(seconds) * time.Second),
		Action:            action,
		EntityType:        entityType,
		FullEntityName:    "test_project-" + name,
		ProjectEntityName: name,
		Status:            status,
	}
}

func (t *ViewTestSuite) newStepStarted(
	container string,
	workflow workflowcommon.WorkflowName,
	seconds int,
	stepID string,
) *wf.StepStartedEvent {
	return &wf.StepStartedEvent{
		BaseWorkflowEvent: t.newBaseEvent(container, workflow, seconds),
		StepID:            stepID,
		Name:              "Step " + stepID,
		Command:           "run-" + stepID,
		Cwd:               "/app",
	}
}

// newWorkflowEvents returns the events of a workflow with one step, which takes a second.
func (t *ViewTestSuite) newWorkflowEvents(
	container string,
	workflow workflowcommon.WorkflowName,
	seconds int,
	exitCode uint8,
) []events.Event {
	stepID := container + workflow.String()

	return []events.Event{
		&wf.StartedEvent{BaseWorkflowEvent: t.newBaseEvent(container, workflow, seconds)},
		t.newStepStarted(container, workflow, seconds, stepID),
		&wf.StepOutputEvent{
			BaseWorkflowEvent: t.newBaseEvent(container, workflow, seconds),
			StepID:            stepID,
			Stdout:            "stdout of " + container + "\r\n",
			Stderr:            "stderr of " + container + "\n",
		},
		&wf.StepCompleteEvent{
			BaseWorkflowEvent: t.newBaseEvent(container, workflow, seconds+1),
			StepID:            stepID,
			ExitCode:          exitCode,
		},
		&wf.CompleteEvent{
			BaseWorkflowEvent: t.newBaseEvent(container, workflow, seconds+1),
			Successful:        exitCode == 0,
		},
	}
}

func (t *ViewTestSuite) publish(published ...events.Event) {
	for _, event := range published {
		t.forwarder.Publish(event)
	}
}

// record records a command that has the given events, and returns the audit logs path.
func (t *ViewTestSuite) record(stateDirectory string, published []events.Event) string {
	mockProject := &compose.MockProject{}
	mockProject.On("GetStateDirectoryRoot").Return(stateDirectory)

	auditor := audit.NewAuditor(
		&context.CliContext{CommandPath: "start", CommandArgs: []string{"start"}, TriggerDateTime: t.now},
		slog.New(slog.DiscardHandler),
		mockProject,
		repository.NewJSONFileRepository[*domain.ExecutionEvent](),
		repository.NewAppendFileStore(),
		repository.NewJSONLinesRepository[domain.TimelineEntry](),
		func() time.Time { return t.now },
	)

	t.Require().NoError(auditor.RecordExecutionEvent("Docker", func() error {
		for _, event := range published {
			auditor.Publish(event)
		}

		return nil
	}))

	return filepath.Join(stateDirectory, "audit_logs")
}

func (t *ViewTestSuite) TestView_MatchesRecordedCommand() {
	const executionEventName = "2026-12-27T09-00-00Z"

	published := []events.Event{
		t.newProgressEvent(progress2.Image, "php", progress2.Build, progress2.InProgress, 0),
		t.newProgressEvent(progress2.Image, "php", progress2.Build, progress2.Complete, 1),
		t.newProgressEvent(progress2.Container, "php-1", progress2.Create, progress2.InProgress, 1),
		t.newProgressEvent(progress2.Container, "php-1", progress2.Create, progress2.Complete, 1),
		t.newProgressEvent(progress2.Container, "db-3", progress2.Start, progress2.InProgress, 1),
		t.newProgressEvent(progress2.Container, "db-3", progress2.Unknown, progress2.Failed, 2),
		&progress.OrchestratorFailedEvent{OccurredAt: t.now.Add(2 * time.Second), Message: "mock error"},
	}
	published = append(published, t.newWorkflowEvents("nginx-1", workflowcommon.PreExecuteContainer, 1, 0)...)
	published = append(published, t.newWorkflowEvents("php-1", workflowcommon.PreExecuteContainer, 1, 0)...)
	published = append(published, t.newWorkflowEvents("php-1", workflowcommon.PostExecuteContainer, 3, 7)...)
	published = append(published,
		&wf.SkippedEvent{
			BaseWorkflowEvent: t.newBaseEvent("db-1", workflowcommon.FirstPreExecuteContainer, 2),
			HasSteps:          true,
		},
		&wf.SkippedEvent{BaseWorkflowEvent: t.newBaseEvent("db-1", workflowcommon.PreExecuteService, 2)},
		&wf.TimedOutEvent{BaseWorkflowEvent: t.newBaseEvent("db-2", workflowcommon.PostExecuteService, 65)},
	)

	auditLogsPath := t.record(t.T().TempDir(), published)
	activeModel := layout.NewActiveModel()
	activeModel.SetActiveModel("execution_event_history")

	var recorded tea.Model = execution_event_overview.NewModel(
		activeModel,
		auditLogsPath,
		repository.NewJSONLinesRepository[domain.TimelineEntry](),
		repository.NewAppendFileStore(),
	)
	recorded = t.sendTo(recorded, messages.ComponentSizeMsg{Width: width, Height: height - headingHeight})
	recorded = t.sendTo(recorded, messages.ExecutionEventHighlighted{
		ExecutionEvent:   executionEventName,
		OrchestratorName: "Docker",
	})
	recorded = t.sendTo(recorded, messages.ExecutionEventSelected{ExecutionEvent: executionEventName})

	t.start()
	t.publish(published...)
	t.send(messages.ExecutionEventEnded{})

	t.press(tea.KeyUp)
	recorded = t.sendTo(recorded, tea.KeyPressMsg{Code: tea.KeyUp})
	t.Contains(t.content(), "mock error")

	for _, expected := range []string{
		"Orchestrator (Docker)  enter",
		rootMessage,
		"db-1  enter",
		"db-2  enter",
		"db-3  enter",
		"nginx-1  enter",
		"php-1  enter",
	} {
		heading, panes, found := strings.Cut(t.view.View().Content, "\n")
		t.Require().True(found)
		t.Contains(ansi.Strip(heading), "Workflow Progress")
		t.Contains(ansi.Strip(panes), expected)
		t.Equal(recorded.View().Content, panes)

		t.press(tea.KeyDown)
		recorded = t.sendTo(recorded, tea.KeyPressMsg{Code: tea.KeyDown})
	}
}

func (t *ViewTestSuite) TestView_ShowsBuildInProgress() {
	t.start()
	t.publish(
		t.newProgressEvent(progress2.Image, "php", progress2.Build, progress2.InProgress, 1),
	)

	content := t.press(tea.KeyUp)
	t.Contains(content, "Orchestrator (Docker)  enter")
	t.Regexp(`… Building image php\s+in progress · \+1\.0s`, content)

	t.publish(t.newProgressEvent(progress2.Image, "php", progress2.Build, progress2.Complete, 9))

	t.Regexp(`✓ Building image php\s+done · \+1\.0s`, t.content())
}

func (t *ViewTestSuite) TestView_FitsWindow() {
	t.publish(t.newWorkflowEvents("php-1", workflowcommon.PreExecuteContainer, 1, 0)...)

	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 20}, {Width: 160, Height: 40}} {
		t.send(size)

		lines := strings.Split(t.content(), "\n")
		t.Require().Len(lines, size.Height)
		t.Equal(size.Width, ansi.StringWidth(lines[headingHeight]))
	}
}

func (t *ViewTestSuite) TestView_ShowsBothPhasesInOneTimeline() {
	t.start()
	t.publish(t.newWorkflowEvents("php-1", workflowcommon.PreStopContainer, 1, 0)...)
	t.publish(t.newWorkflowEvents("php-1", workflowcommon.PreExecuteContainer, 12, 0)...)

	content := t.press(tea.KeyDown)

	t.Equal(1, strings.Count(content, "✓ php-1"))
	t.Regexp(`pre_stop_container\s+succeeded · 1 step · \+1\.0s`, content)
	t.Regexp(`pre_execute_container\s+succeeded · 1 step · \+12\.0s`, content)
}

func (t *ViewTestSuite) TestView_ShowsStepAsItRuns() {
	t.start()
	t.publish(t.newStepStarted("php-1", workflowcommon.PreExecuteContainer, 1, "a"))

	content := t.press(tea.KeyDown)
	t.Regexp(`pre_execute_container\s+incomplete`, content)
	t.Contains(content, "not finished")

	t.publish(&wf.StepCompleteEvent{
		BaseWorkflowEvent: t.newBaseEvent("php-1", workflowcommon.PreExecuteContainer, 11),
		StepID:            "a",
		ExitCode:          3,
	})

	content = t.content()
	t.Contains(content, "exit: 3, took 10.0s")
	t.NotContains(content, "not finished")
}

func (t *ViewTestSuite) TestUpdate_MovesBetweenRootAndContainer() {
	t.publish(t.newWorkflowEvents("php-1", workflowcommon.PreExecuteContainer, 1, 0)...)
	t.Contains(t.content(), rootMessage)

	content := t.press(tea.KeyDown)
	t.Contains(content, "php-1  enter to view")
	t.Contains(content, "pre_execute_container")

	content = t.press(tea.KeyUp)
	t.Contains(content, rootMessage)
	t.NotContains(content, "pre_execute_container")
}

func (t *ViewTestSuite) TestView_WithoutWorkflows() {
	t.start()
	// Every container reports every workflow, including those without steps
	t.publish(&wf.SkippedEvent{BaseWorkflowEvent: t.newBaseEvent("php-1", workflowcommon.PreExecuteContainer, 1)})
	t.NotContains(t.content(), noWorkflowsMessage)

	t.send(messages.ExecutionEventEnded{})
	t.Contains(t.content(), noWorkflowsMessage)
}

func (t *ViewTestSuite) TestView_DoesNotListRecordedCommands() {
	t.T().Chdir(t.T().TempDir())
	t.record(".solo", t.newWorkflowEvents("nginx-1", workflowcommon.PreExecuteContainer, 1, 0))

	t.publish(t.newWorkflowEvents("php-1", workflowcommon.PreExecuteContainer, 1, 0)...)

	content := t.content()
	t.Contains(content, "php-1")
	t.NotContains(content, "nginx-1")
	t.NotContains(content, "COMMAND")
}

func (t *ViewTestSuite) TestInit_RunsCommand() {
	calls := 0
	t.newView(func() error {
		calls++
		t.publish(t.newWorkflowEvents("php-1", workflowcommon.PreExecuteContainer, 2, 0)...)

		return nil
	})
	t.Equal(0, calls)

	t.run()

	t.Equal(1, calls)
	t.Contains(t.content(), "✓ php-1")
}

func (t *ViewTestSuite) TestInit_SendsStartBeforeCommand() {
	var order []string
	t.view = NewView(
		"Docker",
		func() error {
			order = append(order, "command")

			return nil
		},
		func() time.Time {
			order = append(order, "clock")

			return t.now
		},
	)

	cmds := t.initCommands()
	t.Require().Len(cmds, 2)
	t.Empty(order)

	t.Equal(messages.TimelineEntryReceived{
		Entry: domain.TimelineEntry{Time: t.now, Kind: domain.RunStartedEntry},
	}, cmds[0]())
	t.Equal(messages.ExecutionEventEnded{}, cmds[1]())
	t.Equal([]string{"clock", "command"}, order)
}

func (t *ViewTestSuite) assertStaysOpen(err error) {
	t.newView(func() error {
		t.publish(t.newWorkflowEvents("php-1", workflowcommon.PreExecuteContainer, 2, 0)...)

		return err
	})
	t.run()

	t.Contains(t.content(), rootMessage)
	t.Contains(t.press(tea.KeyDown), "php-1  enter to view")
	t.Contains(t.press(tea.KeyEnter), "php-1  enter to expand or collapse")
	t.Contains(t.press(tea.KeyEnter), "stdout of php-1")
	t.Contains(t.press(tea.KeyEscape), "php-1  enter to view")
}

func (t *ViewTestSuite) TestUpdate_StaysOpenAfterSuccess() {
	t.assertStaysOpen(nil)
}

func (t *ViewTestSuite) TestUpdate_StaysOpenAfterFailure() {
	t.assertStaysOpen(errors.New("mock command error"))
}

func (t *ViewTestSuite) TestUpdate_InterruptsRunningCommand() {
	var whileRunning tea.Msg
	t.newView(func() error {
		whileRunning = t.pressInterrupt()

		return nil
	})

	t.run()

	t.Equal(tea.InterruptMsg{}, whileRunning)
}

func (t *ViewTestSuite) TestUpdate_QuitsAfterSuccess() {
	t.run()

	t.Equal(tea.QuitMsg{}, t.pressInterrupt())
	t.NoError(t.view.(View).Err())
}

func (t *ViewTestSuite) TestUpdate_QuitsAfterFailure() {
	commandErr := errors.New("mock command error")
	t.newView(func() error { return commandErr })

	t.run()

	t.Equal(tea.QuitMsg{}, t.pressInterrupt())
	t.Same(commandErr, t.view.(View).Err())
}
