package container_list

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/layout"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/infra/repository"
	mock_repository "github.com/spaulg/solo/test/mocks/host/infra/repository"
)

const executionEventName = "2026-12-27T09-00-00.1Z"
const otherExecutionEventName = "2026-12-27T10-00-00.1Z"
const workflowName = "pre_execute_container"

func TestContainerListModelTestSuite(t *testing.T) {
	suite.Run(t, new(ContainerListModelTestSuite))
}

type ContainerListModelTestSuite struct {
	suite.Suite

	orchestratorName   string
	auditLogsPath      string
	activeModel        *layout.ActiveModel
	timelineRepository *repository.JSONLinesRepository[domain.TimelineEntry]
}

func (t *ContainerListModelTestSuite) SetupTest() {
	t.orchestratorName = ""
	t.auditLogsPath = t.T().TempDir()
	t.timelineRepository = repository.NewJSONLinesRepository[domain.TimelineEntry]()

	t.activeModel = layout.NewActiveModel()
	t.activeModel.SetActiveModel("execution_event_history")
}

func (t *ContainerListModelTestSuite) record(executionEvent string, container string, entry domain.TimelineEntry) {
	entry.Time = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	entry.Container = container
	entry.FullContainerName = "test_project-" + container
	entry.Workflow = workflowName

	t.Require().NoError(t.timelineRepository.Append(
		filepath.Join(t.auditLogsPath, executionEvent, "events.jsonl"),
		entry,
	))
}

// recordUnfinished records a workflow with a step that never finished.
func (t *ContainerListModelTestSuite) recordUnfinished(executionEvent string, container string) {
	t.record(executionEvent, container, domain.TimelineEntry{Kind: domain.WorkflowStartedEntry})
	t.record(executionEvent, container, domain.TimelineEntry{Kind: domain.StepStartedEntry, StepID: "12345"})
}

func (t *ContainerListModelTestSuite) recordFinished(executionEvent string, container string, successful bool) {
	t.recordUnfinished(executionEvent, container)
	t.record(executionEvent, container, domain.TimelineEntry{
		Kind:       domain.WorkflowCompletedEntry,
		Successful: &successful,
	})
}

func (t *ContainerListModelTestSuite) recordReplicas(count int) {
	for i := 1; i <= count; i++ {
		t.recordFinished(executionEventName, fmt.Sprintf("php-%d", i), true)
	}
}

func (t *ContainerListModelTestSuite) newModel(width int, height int) tea.Model {
	var model tea.Model = NewModel(t.activeModel, t.auditLogsPath, t.timelineRepository)
	model, _ = model.Update(messages.ComponentSizeMsg{Width: width, Height: height})

	return model
}

// highlight highlights a command, and returns the result of loading it.
func (t *ContainerListModelTestSuite) highlight(model tea.Model, executionEvent string) (tea.Model, tea.Msg) {
	model, cmd := model.Update(messages.ExecutionEventHighlighted{
		ExecutionEvent:   executionEvent,
		OrchestratorName: t.orchestratorName,
	})
	t.Require().NotNil(cmd)

	return model, cmd()
}

// newLoadedModel returns a model that has loaded a command, but not been entered.
func (t *ContainerListModelTestSuite) newLoadedModel(width int, height int) tea.Model {
	model, loaded := t.highlight(t.newModel(width, height), executionEventName)
	model, _ = model.Update(loaded)

	return model
}

func (t *ContainerListModelTestSuite) enter(model tea.Model) (tea.Model, tea.Cmd) {
	return model.Update(messages.ExecutionEventSelected{ExecutionEvent: executionEventName})
}

// newEnteredModel returns a model that has the focus and its first container selected.
func (t *ContainerListModelTestSuite) newEnteredModel(width int, height int) tea.Model {
	model, _ := t.enter(t.newLoadedModel(width, height))
	model, cmd := t.press(model, tea.KeyDown)
	t.Equal("php-1", t.selectedName(cmd))

	return model
}

// selectedName returns the name of the container a command selects.
func (t *ContainerListModelTestSuite) selectedName(cmd tea.Cmd) string {
	t.Require().NotNil(cmd)

	selected, ok := cmd().(messages.ContainerSelected)
	t.Require().True(ok)
	t.Equal(executionEventName, selected.ExecutionEventName)
	t.Require().NotNil(selected.Container)

	return selected.Container.Name
}

func (t *ContainerListModelTestSuite) assertDeselected(cmd tea.Cmd) {
	t.Require().NotNil(cmd)
	t.Equal(messages.ContainerDeselected{}, cmd())
}

// assertRootSelected checks that the root entry, and nothing else, is styled as selected.
func (t *ContainerListModelTestSuite) assertRootSelected(model tea.Model) {
	content := model.View().Content
	t.Contains(content, DefaultStyles().Selected.Render("Containers"))
	t.NotContains(content, DefaultStyles().Selected.Render(domain.OrchestratorTitle(model.(Model).orchestratorName)))

	for _, container := range model.(Model).containers {
		t.NotContains(content, DefaultStyles().Selected.Render(container.Name))
	}
}

func (t *ContainerListModelTestSuite) assertNoContainers(cmd tea.Cmd) {
	t.Require().NotNil(cmd)
	t.Equal(messages.ContainerSelected{ExecutionEventName: executionEventName}, cmd())
}

func (t *ContainerListModelTestSuite) assertOrchestratorSelected(
	cmd tea.Cmd,
	orchestrator domain.OrchestratorTimeline,
) {
	t.Require().NotNil(cmd)
	t.Equal(messages.OrchestratorSelected{
		ExecutionEventName: executionEventName,
		OrchestratorName:   t.orchestratorName,
		Orchestrator:       orchestrator,
	}, cmd())
}

func (t *ContainerListModelTestSuite) press(model tea.Model, code rune) (tea.Model, tea.Cmd) {
	return model.Update(tea.KeyPressMsg{Code: code})
}

func (t *ContainerListModelTestSuite) content(model tea.Model) string {
	return ansi.Strip(model.View().Content)
}

// assertVisibleWhileSelecting presses a key until the last of the expected containers,
// checking that each is visible once selected.
func (t *ContainerListModelTestSuite) assertVisibleWhileSelecting(
	model tea.Model,
	code rune,
	height int,
	expected []string,
) tea.Model {
	for _, name := range expected {
		var cmd tea.Cmd
		model, cmd = t.press(model, code)

		t.Equal(name, t.selectedName(cmd))
		t.Contains(t.content(model), name)
		t.Len(strings.Split(t.content(model), "\n"), height)
	}

	return model
}

func (t *ContainerListModelTestSuite) TestView_ListsEachReplica() {
	t.recordFinished(executionEventName, "nginx-1", true)
	t.recordReplicas(3)

	content := t.content(t.newLoadedModel(40, 10))

	t.Equal(
		[]string{"Orchestrator", "Containers", "✓", "nginx-1", "✓", "php-1", "✓", "php-2", "✓", "php-3"},
		strings.Fields(content),
	)
	t.NotContains(content, workflowName)
}

func (t *ContainerListModelTestSuite) TestView_StatusesDifferWithoutColour() {
	t.recordFinished(executionEventName, "php-1", true)
	t.recordFinished(executionEventName, "php-2", false)
	t.recordUnfinished(executionEventName, "php-3")

	t.Equal(
		[]string{"Orchestrator", "Containers", "✓", "php-1", "✗", "php-2", "…", "php-3"},
		strings.Fields(t.content(t.newLoadedModel(40, 10))),
	)
}

func (t *ContainerListModelTestSuite) TestView_LoadFails() {
	mockTimelineRepository := &mock_repository.MockTimelineRepository{}
	mockTimelineRepository.On("Load", mock.Anything).Return(nil, errors.New("mock load error"))

	var model tea.Model = NewModel(t.activeModel, t.auditLogsPath, mockTimelineRepository)
	model, _ = model.Update(messages.ComponentSizeMsg{Width: 40, Height: 10})
	model, loaded := t.highlight(model, executionEventName)
	model, cmd := model.Update(loaded)

	t.Nil(cmd)
	t.Contains(t.content(model), "mock load error")

	_, cmd = t.enter(model)
	t.Nil(cmd)
}

func (t *ContainerListModelTestSuite) TestView_KeepsSelectionVisible() {
	t.recordReplicas(6)

	model := t.assertVisibleWhileSelecting(
		t.newEnteredModel(40, 3), tea.KeyDown, 3, []string{"php-2", "php-3", "php-4", "php-5", "php-6"},
	)

	t.assertVisibleWhileSelecting(model, tea.KeyUp, 3, []string{"php-5", "php-4", "php-3", "php-2", "php-1"})
}

func (t *ContainerListModelTestSuite) TestView_KeepsSelectionVisibleWhenNamesWrap() {
	for i := 1; i <= 4; i++ {
		t.recordFinished(executionEventName, fmt.Sprintf("a_long_service_name-%d", i), true)
	}

	model, _ := t.enter(t.newLoadedModel(12, 3))

	for i := 1; i <= 4; i++ {
		var cmd tea.Cmd
		model, cmd = t.press(model, tea.KeyDown)
		t.Equal(fmt.Sprintf("a_long_service_name-%d", i), t.selectedName(cmd))

		joined := strings.Join(strings.Fields(t.content(model)), "")
		t.Contains(joined, fmt.Sprintf("✓a_long_service_name-%d", i))
	}
}

func (t *ContainerListModelTestSuite) TestView_KeepsSelectionVisibleAfterResize() {
	t.recordReplicas(6)

	model := t.assertVisibleWhileSelecting(
		t.newEnteredModel(40, 10), tea.KeyDown, 10, []string{"php-2", "php-3", "php-4", "php-5", "php-6"},
	)

	model, _ = model.Update(messages.ComponentSizeMsg{Width: 40, Height: 2})
	t.Contains(t.content(model), "php-6")

	// Growing again leaves no unused space above the list
	model, _ = model.Update(messages.ComponentSizeMsg{Width: 40, Height: 10})
	t.Contains(t.content(model), "php-1")
}

func (t *ContainerListModelTestSuite) TestUpdate_SelectsWithLetterKeys() {
	t.recordReplicas(2)
	model := t.newEnteredModel(40, 10)

	model, cmd := t.press(model, 'j')
	t.Equal("php-2", t.selectedName(cmd))

	_, cmd = t.press(model, 'k')
	t.Equal("php-1", t.selectedName(cmd))
}

func (t *ContainerListModelTestSuite) TestUpdate_StopsAtEnds() {
	t.recordReplicas(1)
	model, _ := t.enter(t.newLoadedModel(40, 10))

	model, cmd := t.press(model, tea.KeyUp)
	t.assertOrchestratorSelected(cmd, domain.OrchestratorTimeline{})

	model, cmd = t.press(model, tea.KeyUp)
	t.Nil(cmd)

	model, cmd = t.press(model, tea.KeyDown)
	t.assertDeselected(cmd)
	t.assertRootSelected(model)

	model, cmd = t.press(model, tea.KeyDown)
	t.Equal("php-1", t.selectedName(cmd))

	_, cmd = t.press(model, tea.KeyDown)
	t.Nil(cmd)
}

func (t *ContainerListModelTestSuite) TestUpdate_EnterFocusesTimeline() {
	t.recordReplicas(1)

	_, cmd := t.press(t.newEnteredModel(40, 10), tea.KeyEnter)
	t.Require().NotNil(cmd)
	t.Equal(messages.TimelineFocused{}, cmd())
}

func (t *ContainerListModelTestSuite) TestUpdate_EscapeReturnsToCommands() {
	t.recordReplicas(1)

	_, cmd := t.press(t.newEnteredModel(40, 10), tea.KeyEscape)
	t.Require().NotNil(cmd)
	t.Equal(messages.ExecutionEventDeselected{}, cmd())
}

func (t *ContainerListModelTestSuite) TestUpdate_TakesFocusBackFromTimeline() {
	t.recordReplicas(2)
	model := t.newEnteredModel(40, 10)
	t.activeModel.SetActiveModel("container_timeline")

	model, cmd := t.press(model, tea.KeyDown)
	t.Nil(cmd)

	model, _ = model.Update(messages.TimelineUnfocused{})
	_, cmd = t.press(model, tea.KeyDown)
	t.Equal("php-2", t.selectedName(cmd))
}

func (t *ContainerListModelTestSuite) TestUpdate_DiscardsResultForAnotherCommand() {
	t.recordFinished(executionEventName, "php-1", true)
	t.recordFinished(otherExecutionEventName, "nginx-1", true)

	model, loaded := t.highlight(t.newModel(40, 10), otherExecutionEventName)
	model, latestLoaded := t.highlight(model, executionEventName)

	model, _ = model.Update(latestLoaded)
	model, _ = model.Update(loaded)

	t.Contains(t.content(model), "php-1")
	t.NotContains(t.content(model), "nginx-1")
}

func (t *ContainerListModelTestSuite) TestUpdate_EnteredBeforeLoaded() {
	t.recordReplicas(2)

	model, loaded := t.highlight(t.newModel(40, 10), executionEventName)
	model, cmd := t.enter(model)
	t.Nil(cmd)

	model, _ = model.Update(loaded)
	t.assertRootSelected(model)

	_, cmd = t.press(model, tea.KeyDown)
	t.Equal("php-1", t.selectedName(cmd))
}

func (t *ContainerListModelTestSuite) TestUpdate_EntersAtRoot() {
	t.recordReplicas(2)

	model, cmd := t.enter(t.newLoadedModel(40, 10))
	t.assertDeselected(cmd)
	t.assertRootSelected(model)

	// There is no timeline to move the focus to
	_, cmd = t.press(model, tea.KeyEnter)
	t.Nil(cmd)
}

func (t *ContainerListModelTestSuite) TestUpdate_ReturnsToRoot() {
	t.recordReplicas(6)

	model, cmd := t.press(t.newEnteredModel(40, 2), tea.KeyUp)
	t.assertDeselected(cmd)
	t.assertRootSelected(model)
	t.True(t.activeModel.IsActive("container_list"))

	_, cmd = t.press(model, tea.KeyDown)
	t.Equal("php-1", t.selectedName(cmd))
}

func (t *ContainerListModelTestSuite) TestView_RootIsNotSelectedUntilEntered() {
	t.recordReplicas(1)

	content := t.newLoadedModel(40, 10).View().Content
	t.Contains(content, "Containers")
	t.NotContains(content, DefaultStyles().Selected.Render("Containers"))
}

func (t *ContainerListModelTestSuite) TestUpdate_LeftBeforeLoaded() {
	t.recordReplicas(1)

	model, loaded := t.highlight(t.newModel(40, 10), executionEventName)
	model, _ = t.enter(model)
	model, _ = t.press(model, tea.KeyEscape)

	_, cmd := model.Update(loaded)
	t.Nil(cmd)
}

func (t *ContainerListModelTestSuite) TestUpdate_WithoutContainers() {
	model, loaded := t.highlight(t.newModel(40, 10), executionEventName)
	model, cmd := model.Update(loaded)
	t.assertNoContainers(cmd)

	model, cmd = t.enter(model)
	t.assertNoContainers(cmd)

	for _, code := range []rune{tea.KeyDown, tea.KeyEnter} {
		model, cmd = t.press(model, code)
		t.Nil(cmd)
	}

	model, cmd = t.press(model, tea.KeyUp)
	t.assertOrchestratorSelected(cmd, domain.OrchestratorTimeline{})

	model, cmd = t.press(model, tea.KeyDown)
	t.assertNoContainers(cmd)

	_, cmd = t.press(model, tea.KeyEscape)
	t.Require().NotNil(cmd)
	t.Equal(messages.ExecutionEventDeselected{}, cmd())
}

func (t *ContainerListModelTestSuite) newLiveModel(width int, height int) tea.Model {
	var model tea.Model = NewModel(t.activeModel, "", nil, WithLiveUpdates("Docker"))
	model, _ = model.Update(messages.ComponentSizeMsg{Width: width, Height: height})

	return model
}

// receive sends the start of a workflow with one step in each container.
func (t *ContainerListModelTestSuite) receive(model tea.Model, containers ...string) tea.Model {
	for _, container := range containers {
		var cmd tea.Cmd
		model, cmd = model.Update(messages.TimelineEntryReceived{Entry: domain.TimelineEntry{
			Time:              time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC),
			Kind:              domain.StepStartedEntry,
			Container:         container,
			FullContainerName: "test_project-" + container,
			Workflow:          workflowName,
			StepID:            container,
		}})
		t.Nil(cmd)
	}

	return model
}

func (t *ContainerListModelTestSuite) liveSelectedName(cmd tea.Cmd) string {
	t.Require().NotNil(cmd)

	selected, ok := cmd().(messages.ContainerSelected)
	t.Require().True(ok)
	t.Require().NotNil(selected.Container)

	return selected.Container.Name
}

func (t *ContainerListModelTestSuite) TestLiveUpdates_RootStaysSelected() {
	model := t.newLiveModel(40, 10)
	t.True(t.activeModel.IsActive("container_list"))
	t.Equal([]string{"Orchestrator", "(Docker)", "Containers"}, strings.Fields(t.content(model)))
	t.assertRootSelected(model)

	model = t.receive(model, "php-1", "nginx-1")

	t.Equal([]string{"Orchestrator", "(Docker)", "Containers", "…", "nginx-1", "…", "php-1"}, strings.Fields(t.content(model)))
	t.assertRootSelected(model)
}

func (t *ContainerListModelTestSuite) TestLiveUpdates_StatusChanges() {
	successful := true
	model := t.receive(t.newLiveModel(40, 10), "php-1")

	model, _ = model.Update(messages.TimelineEntryReceived{Entry: domain.TimelineEntry{
		Kind:              domain.WorkflowCompletedEntry,
		Container:         "php-1",
		FullContainerName: "test_project-php-1",
		Workflow:          workflowName,
		Successful:        &successful,
	}})

	t.Equal([]string{"Orchestrator", "(Docker)", "Containers", "✓", "php-1"}, strings.Fields(t.content(model)))
}

func (t *ContainerListModelTestSuite) TestLiveUpdates_KeepsSelectedContainer() {
	model := t.receive(t.newLiveModel(40, 10), "nginx-1", "php-1")
	model, _ = t.press(model, tea.KeyDown)
	model, cmd := t.press(model, tea.KeyDown)
	t.Equal("php-1", t.liveSelectedName(cmd))

	model = t.receive(model, "db-1")

	content := model.View().Content
	t.Contains(content, "db-1")
	t.Contains(content, DefaultStyles().Selected.Render("php-1"))

	_, cmd = t.press(model, tea.KeyUp)
	t.Equal("nginx-1", t.liveSelectedName(cmd))
}

func (t *ContainerListModelTestSuite) TestLiveUpdates_Keys() {
	for _, keys := range [][2]rune{{tea.KeyDown, tea.KeyUp}, {'j', 'k'}} {
		model := t.receive(t.newLiveModel(40, 10), "nginx-1", "php-1")

		model, cmd := t.press(model, keys[0])
		t.Equal("nginx-1", t.liveSelectedName(cmd))

		_, cmd = t.press(model, tea.KeyEnter)
		t.Require().NotNil(cmd)
		t.Equal(messages.TimelineFocused{}, cmd())

		model, cmd = t.press(model, keys[1])
		t.assertDeselected(cmd)
		t.assertRootSelected(model)
	}
}

func (t *ContainerListModelTestSuite) TestLiveUpdates_IgnoresEscape() {
	model, _ := t.press(t.receive(t.newLiveModel(40, 10), "php-1"), tea.KeyDown)
	content := model.View().Content
	t.Contains(content, DefaultStyles().Selected.Render("php-1"))

	model, cmd := t.press(model, tea.KeyEscape)

	t.Nil(cmd)
	t.Equal(content, model.View().Content)
	t.True(t.activeModel.IsActive("container_list"))
}

// recordEntry records an entry that is not about a container.
func (t *ContainerListModelTestSuite) recordEntry(entry domain.TimelineEntry) {
	entry.Time = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	t.Require().NoError(t.timelineRepository.Append(
		filepath.Join(t.auditLogsPath, executionEventName, "events.jsonl"),
		entry,
	))
}

func (t *ContainerListModelTestSuite) recordNetworkAction(kind domain.TimelineEntryKind) {
	t.recordEntry(domain.TimelineEntry{
		Kind: kind, ResourceType: "Network", Resource: "default", Action: "Creating",
	})
}

// firstLines returns the first two lines, without trailing spaces.
func (t *ContainerListModelTestSuite) firstLines(model tea.Model) []string {
	lines := strings.Split(t.content(model), "\n")
	t.Require().GreaterOrEqual(len(lines), 2)

	return []string{strings.TrimRight(lines[0], " "), strings.TrimRight(lines[1], " ")}
}

func (t *ContainerListModelTestSuite) TestView_OrchestratorIsAboveContainers() {
	t.orchestratorName = "Docker"
	t.recordNetworkAction(domain.ActionStartedEntry)
	t.recordNetworkAction(domain.ActionCompletedEntry)
	t.record(executionEventName, "php-1", domain.TimelineEntry{
		Kind: domain.ActionCompletedEntry, ResourceType: "Container", Action: "Creating",
	})

	model := t.newLoadedModel(40, 10)

	t.Equal([]string{" Orchestrator (Docker) ✓", " Containers"}, t.firstLines(model))
	t.Contains(t.content(model), " ✓ php-1")
}

func (t *ContainerListModelTestSuite) TestView_OrchestratorIsNotKnown() {
	t.recordReplicas(1)

	t.Equal([]string{" Orchestrator", " Containers"}, t.firstLines(t.newLoadedModel(40, 10)))
}

func (t *ContainerListModelTestSuite) TestView_OrchestratorIncomplete() {
	t.orchestratorName = "Docker"
	t.recordNetworkAction(domain.ActionStartedEntry)

	t.Equal(" Orchestrator (Docker) …", t.firstLines(t.newLoadedModel(40, 10))[0])
}

func (t *ContainerListModelTestSuite) TestView_OrchestratorFailed() {
	t.orchestratorName = "Docker"
	t.recordNetworkAction(domain.ActionStartedEntry)
	t.recordEntry(domain.TimelineEntry{Kind: domain.OrchestratorFailedEntry, Error: "mock error"})

	t.Equal(" Orchestrator (Docker) ✗", t.firstLines(t.newLoadedModel(40, 10))[0])
}

func (t *ContainerListModelTestSuite) TestUpdate_SelectsOrchestrator() {
	t.orchestratorName = "Docker"
	t.recordReplicas(1)

	model, cmd := t.press(t.newEnteredModel(40, 10), tea.KeyUp)
	t.assertDeselected(cmd)

	model, cmd = t.press(model, tea.KeyUp)
	t.assertOrchestratorSelected(cmd, domain.OrchestratorTimeline{})
	t.Contains(model.View().Content, DefaultStyles().Selected.Render("Orchestrator (Docker)"))
	t.NotContains(model.View().Content, DefaultStyles().Selected.Render("Containers"))

	_, cmd = t.press(model, tea.KeyEnter)
	t.Require().NotNil(cmd)
	t.Equal(messages.TimelineFocused{}, cmd())

	_, cmd = t.press(model, tea.KeyEscape)
	t.Require().NotNil(cmd)
	t.Equal(messages.ExecutionEventDeselected{}, cmd())
}

// The timeline pane still has to say that there are no workflows after leaving the command.
func (t *ContainerListModelTestSuite) TestUpdate_LeavesOrchestratorWithoutContainers() {
	model, _ := t.enter(t.newLoadedModel(40, 10))
	model, _ = t.press(model, tea.KeyUp)

	_, cmd := t.press(model, tea.KeyEscape)
	t.Require().NotNil(cmd)

	batch, ok := cmd().(tea.BatchMsg)
	t.Require().True(ok)

	var sent []tea.Msg
	for _, batched := range batch {
		sent = append(sent, batched())
	}

	t.ElementsMatch([]tea.Msg{
		messages.ExecutionEventDeselected{},
		messages.ContainerSelected{ExecutionEventName: executionEventName},
	}, sent)
}

func (t *ContainerListModelTestSuite) receiveEntry(model tea.Model, entry domain.TimelineEntry) tea.Model {
	model, cmd := model.Update(messages.TimelineEntryReceived{Entry: entry})
	t.Nil(cmd)

	return model
}

func (t *ContainerListModelTestSuite) TestLiveUpdates_OrchestratorStaysSelected() {
	model, cmd := t.press(t.newLiveModel(40, 10), tea.KeyUp)
	t.Require().NotNil(cmd)
	t.Equal(messages.OrchestratorSelected{OrchestratorName: "Docker"}, cmd())
	t.Contains(model.View().Content, DefaultStyles().Selected.Render("Orchestrator (Docker)"))

	model = t.receiveEntry(model, domain.TimelineEntry{
		Kind: domain.ActionStartedEntry, ResourceType: "Image", Resource: "php", Action: "Building",
	})
	model = t.receive(model, "php-1")

	t.Equal([]string{" Orchestrator (Docker) …", " Containers"}, t.firstLines(model))
	t.Contains(model.View().Content, DefaultStyles().Selected.Render("Orchestrator (Docker)"))
}

// Whether there are no containers is not known until the command has ended.
func (t *ContainerListModelTestSuite) TestLiveUpdates_LeavesOrchestratorWithoutContainers() {
	model, _ := t.press(t.newLiveModel(40, 10), tea.KeyUp)

	_, cmd := t.press(model, tea.KeyDown)
	t.assertDeselected(cmd)

	model, _ = model.Update(messages.ExecutionEventEnded{})
	_, cmd = t.press(model, tea.KeyDown)
	t.Require().NotNil(cmd)
	t.Equal(messages.ContainerSelected{}, cmd())
}
