package workflow_progress

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/common/infra/logging"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/app/event_manager"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	"github.com/spaulg/solo/test/mocks/host/domain/compose"
)

const waitLimit = 5 * time.Second

func TestViewTestSuite(t *testing.T) {
	suite.Run(t, new(ViewTestSuite))
}

type ViewTestSuite struct {
	suite.Suite

	stateDirectory string
	soloCtx        *context.CliContext
	eventManager   *event_manager.Manager

	model tea.Model
	// quit and interrupted record that the view asked to end
	quit        bool
	interrupted bool
}

func (t *ViewTestSuite) SetupTest() {
	t.stateDirectory = t.T().TempDir()
	t.quit = false
	t.interrupted = false

	mockProject := &compose.MockProject{}
	mockProject.On("Name").Return("test")
	mockProject.On("ResolveStateDirectory", mock.Anything).Return(filepath.Join(t.stateDirectory, "file"))

	t.soloCtx = &context.CliContext{
		Project:         mockProject,
		Logger:          slog.New(logging.NewBlackHoleHandler()),
		TriggerDateTime: time.Now(),
	}
	t.eventManager = event_manager.NewEventManager()
	t.show(nil)
}

// show creates the view under test, without running its work.
func (t *ViewTestSuite) show(work Work, opts ...Option) {
	t.model = NewView(t.soloCtx, t.eventManager, "solo start", work, opts...)
	t.send(tea.WindowSizeMsg{Width: 120, Height: 16})
}

func (t *ViewTestSuite) view() View {
	view, ok := t.model.(View)
	t.Require().True(ok)

	return view
}

func (t *ViewTestSuite) content() string {
	return ansi.Strip(t.model.View().Content)
}

func (t *ViewTestSuite) heading() string {
	return strings.TrimSpace(strings.Split(t.content(), "\n")[0])
}

// send updates the view, then does the same for every message that results.
func (t *ViewTestSuite) send(msg tea.Msg) {
	var cmd tea.Cmd
	t.model, cmd = t.model.Update(msg)
	t.run(cmd)
}

func (t *ViewTestSuite) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}

	// Do not wait for events that nothing is going to send
	result := make(chan tea.Msg, 1)
	go func() {
		result <- cmd()
	}()

	select {
	case msg := <-result:
		switch m := msg.(type) {
		case nil:
		case tea.BatchMsg:
			for _, batched := range m {
				t.run(batched)
			}
		case tea.QuitMsg:
			t.quit = true
		case tea.InterruptMsg:
			t.interrupted = true
		default:
			t.send(m)
		}

	case <-time.After(20 * time.Millisecond):
	}
}

func (t *ViewTestSuite) events(events ...any) {
	t.send(queuedEvents(events))
}

func (t *ViewTestSuite) press(key string) {
	switch key {
	case "ctrl+c":
		t.send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	case "c":
		t.send(tea.KeyPressMsg{Code: 'c', Text: "c"})
	case "down":
		t.send(tea.KeyPressMsg{Code: tea.KeyDown})
	case "up":
		t.send(tea.KeyPressMsg{Code: tea.KeyUp})
	default:
		t.Failf("unknown key", "%s", key)
	}
}

// startWork runs the commands that Init returns, as Bubble Tea does.
func (t *ViewTestSuite) startWork() {
	batch, ok := t.model.Init()().(tea.BatchMsg)
	t.Require().True(ok)

	for _, cmd := range batch {
		if cmd != nil {
			go cmd()
		}
	}
}

// receive collects everything put on the queue, up to the result of the work.
func (t *ViewTestSuite) receive() []any {
	var received []any
	deadline := time.After(waitLimit)

	for {
		result := make(chan tea.Msg, 1)
		go func() {
			result <- t.view().queue.next()
		}()

		select {
		case msg := <-result:
			events, ok := msg.(queuedEvents)
			t.Require().True(ok)
			received = append(received, events...)

			if _, ok := received[len(received)-1].(workFinished); ok {
				return received
			}

		case <-deadline:
			t.FailNow("timed out waiting for the work to finish")
		}
	}
}

func (t *ViewTestSuite) TestInit_RunsWorkAndDeliversEventsInOrder() {
	workErr := errors.New("work failed")
	runs := 0

	t.show(func(_ func()) error {
		runs++

		for i := range 1000 {
			t.eventManager.Publish(stepOutput("php-1", workflowcommon.PreStartContainer, "A", fmt.Sprint(i)))
		}

		return workErr
	})

	// The test takes the place of the command that waits for events
	go t.view().runWork()
	received := t.receive()

	t.Equal(1, runs)
	t.Require().Len(received, 1001)
	for i := range 1000 {
		t.Equal(fmt.Sprint(i), received[i].(*wf.StepOutputEvent).Stdout)
	}

	t.Equal(workFinished{err: workErr}, received[1000])
}

func (t *ViewTestSuite) TestInit_ReturnsWorkAndEventCommands() {
	started := make(chan struct{})

	t.show(func(_ func()) error {
		close(started)
		return nil
	})
	t.startWork()

	select {
	case <-started:
	case <-time.After(waitLimit):
		t.Fail("work was not started")
	}
}

func (t *ViewTestSuite) TestInit_ReleasesLockBeforeResult() {
	t.Require().NoError(t.soloCtx.TryLock())
	other := &context.CliContext{Project: t.soloCtx.Project}

	t.show(func(_ func()) error {
		t.Error(other.TryLock())
		return nil
	})

	go t.view().runWork()
	t.receive()

	t.NoError(other.TryLock())
	t.NoError(other.Unlock())
}

func (t *ViewTestSuite) TestFinishWithoutDisplay() {
	workErr := errors.New("work failed")
	runs := 0

	t.show(func(awaitCleanup func()) error {
		runs++

		// More than can be queued, with nothing receiving them
		for range eventQueueSize * 2 {
			t.eventManager.Publish(stepOutput("php-1", workflowcommon.PreStartContainer, "A", "output"))
		}

		awaitCleanup()

		return workErr
	})

	view := t.view()
	go view.runWork()

	result := make(chan error, 1)
	go func() {
		result <- view.FinishWithoutDisplay()
	}()

	select {
	case err := <-result:
		t.Equal(workErr, err)
		t.Equal(1, runs)
	case <-time.After(waitLimit):
		t.Fail("work did not finish")
	}
}

func (t *ViewTestSuite) TestWorking_ShowsNothingUntilContainersAreAwaited() {
	t.False(t.model.View().AltScreen)
	t.Empty(t.model.View().Content)

	t.events(awaited("php-1"))

	t.True(t.model.View().AltScreen)
	t.Contains(t.content(), "php-1")
}

func (t *ViewTestSuite) TestWorking_QuitsIfThereWasNothingToWaitFor() {
	t.events(workFinished{})

	t.True(t.quit)
	t.True(t.view().Finished())
	t.Empty(t.model.View().Content)
	t.Empty(t.view().Summary())
}

func (t *ViewTestSuite) TestWorking_Layout() {
	t.events(
		awaited("php-1", "web-1"),
		stepStarted("php-1", workflowcommon.PreStartContainer, "A"),
	)
	t.events(stepOutput("php-1", workflowcommon.PreStartContainer, "A", "installing\n"))

	teatest.RequireEqualOutput(t.T(), []byte(t.content()))
}

func (t *ViewTestSuite) TestWorking_WorkflowsFromBothPartsCanBeSelected() {
	t.events(
		awaited("php-1"),
		stepStarted("php-1", workflowcommon.PreStopContainer, "A"),
		stepComplete("php-1", workflowcommon.PreStopContainer, "A", 0),
		workflowComplete("php-1", workflowcommon.PreStopContainer, true),
		awaited("php-1"),
		stepStarted("php-1", workflowcommon.PreStartContainer, "B"),
	)

	t.Contains(t.content(), "pre_stop_container › php-1")
	t.press("down")
	t.Contains(t.content(), "pre_start_container › php-1")
	t.press("up")
	t.Contains(t.content(), "pre_stop_container › php-1")
}

func (t *ViewTestSuite) TestWorking_OneFailsWhileAnotherUpdates() {
	workflowName := workflowcommon.PreStartContainer

	t.events(awaited("php-1", "web-1"), stepStarted("php-1", workflowName, "A"), stepStarted("web-1", workflowName, "B"))
	t.events(stepComplete("php-1", workflowName, "A", 2), workflowComplete("php-1", workflowName, false))
	t.Contains(t.content(), "✗ php-1 failed (exit 2)")
	t.Contains(t.content(), "run A (path: /app, exit: 2)")
	t.Contains(t.content(), "● web-1 running")

	t.press("down")
	t.events(stepOutput("web-1", workflowName, "B", "still going\n"))
	t.Contains(t.content(), "still going")

	t.events(stepComplete("web-1", workflowName, "B", 0), workflowComplete("web-1", workflowName, true))
	t.Contains(t.content(), "✓ web-1 succeeded")
}

func (t *ViewTestSuite) TestWorking_JoinsConsecutiveOutput() {
	workflowName := workflowcommon.PreStartContainer

	t.events(
		awaited("php-1", "web-1"),
		stepStarted("php-1", workflowName, "A"),
		stepStarted("web-1", workflowName, "B"),
	)
	t.events(
		stepOutput("php-1", workflowName, "A", "o"),
		stepOutput("web-1", workflowName, "B", "elsewhere\n"),
		stepOutput("php-1", workflowName, "A", "ne\nt"),
		stepOutput("php-1", workflowName, "A", "wo\n"),
	)

	t.Contains(t.content(), "   one ")
	t.Contains(t.content(), "   two ")
	t.NotContains(t.content(), "elsewhere")
}

func (t *ViewTestSuite) TestWorking_Resizing() {
	for i := range 20 {
		t.events(awaited("php-1"), stepStarted(fmt.Sprintf("php-%02d", i), workflowcommon.PreStartContainer, "A"))
	}

	for _, size := range []tea.WindowSizeMsg{{Width: 60, Height: 10}, {Width: 200, Height: 50}, {Width: 80, Height: 24}} {
		t.send(size)

		width, height := lipgloss.Size(t.model.View().Content)
		t.Equal(size.Width, width)
		t.Equal(size.Height, height)
	}

	for range 19 {
		t.press("down")
	}
	t.Contains(t.content(), "› php-19")
}

func (t *ViewTestSuite) runToFinish(err error, workflowName workflowcommon.WorkflowName, exitCode uint8) {
	t.events(
		awaited("php-1", "web-1"),
		stepStarted("php-1", workflowName, "A"),
		stepComplete("php-1", workflowName, "A", exitCode),
		workflowComplete("php-1", workflowName, exitCode == 0),
		stepStarted("web-1", workflowName, "B"),
		stepComplete("web-1", workflowName, "B", 0),
		workflowComplete("web-1", workflowName, true),
		workFinished{err: err},
	)
}

func (t *ViewTestSuite) TestFinished_Succeeded() {
	t.runToFinish(nil, workflowcommon.PreStartContainer, 0)

	t.True(t.view().Finished())
	t.NoError(t.view().Err())
	t.Equal("solo start: succeeded — Ctrl+C to close", t.heading())
	t.False(t.quit)
}

func (t *ViewTestSuite) TestFinished_SucceededWithWarnings() {
	t.runToFinish(nil, workflowcommon.PreStopContainer, 1)

	t.Equal("solo start: succeeded with warnings — Ctrl+C to close", t.heading())
	t.Contains(t.content(), "! php-1 failed (exit 1, warning)")
	t.NoError(t.view().Err())
}

func (t *ViewTestSuite) TestFinished_Failed() {
	workErr := errors.New("work failed")
	t.runToFinish(workErr, workflowcommon.PreStartContainer, 2)

	t.Equal("solo start: failed — Ctrl+C to close", t.heading())
	t.Equal(workErr, t.view().Err())
	t.False(t.quit)
}

func (t *ViewTestSuite) TestFinished_RemainsNavigable() {
	t.runToFinish(nil, workflowcommon.PreStartContainer, 0)
	t.Contains(t.content(), "run A")

	t.press("down")
	t.Contains(t.content(), "run B")
}

func (t *ViewTestSuite) TestCtrlC_InterruptsWhileWorking() {
	t.press("ctrl+c")
	t.True(t.interrupted)

	t.interrupted = false
	t.events(awaited("php-1"))
	t.press("ctrl+c")

	t.True(t.interrupted)
	t.False(t.quit)
	t.False(t.view().Finished())
}

func (t *ViewTestSuite) TestCtrlC_ClosesOnceFinished() {
	t.runToFinish(nil, workflowcommon.PreStartContainer, 0)
	t.press("ctrl+c")

	t.True(t.quit)
	t.False(t.interrupted)
}

func (t *ViewTestSuite) cleanupPermitted() bool {
	select {
	case <-t.view().queue.cleanupPermitted:
		return true
	default:
		return false
	}
}

func (t *ViewTestSuite) destroyThenRequestCleanup() {
	workflowName := workflowcommon.PreDestroyContainer

	t.events(
		awaited("php-1", "web-1"),
		stepStarted("php-1", workflowName, "A"),
	)
	t.events(
		stepOutput("php-1", workflowName, "A", "goodbye\n"),
		stepComplete("php-1", workflowName, "A", 0),
		workflowComplete("php-1", workflowName, true),
		stepStarted("web-1", workflowName, "B"),
		stepComplete("web-1", workflowName, "B", 0),
		workflowComplete("web-1", workflowName, true),
		cleanupRequested{},
	)
}

func (t *ViewTestSuite) TestCleanup_PausesForPermission() {
	t.destroyThenRequestCleanup()

	t.Equal("solo start: waiting to clean up — c to clean up, Ctrl+C to cancel", t.heading())
	t.False(t.cleanupPermitted())

	// Still navigable
	t.Contains(t.content(), "goodbye")
	t.press("down")
	t.Contains(t.content(), "run B")
	t.False(t.cleanupPermitted())

	t.press("c")
	t.True(t.cleanupPermitted())
	t.Equal("solo start: cleaning up", t.heading())
	t.NotContains(t.content(), "run B")
	t.False(t.quit)

	t.events(workFinished{})
	t.True(t.quit)
	t.True(t.view().Finished())
}

func (t *ViewTestSuite) TestCleanup_KeyDoesNothingInOtherStates() {
	t.press("c")
	t.events(awaited("php-1"))
	t.press("c")
	t.False(t.cleanupPermitted())

	t.events(workFinished{})
	t.press("c")
	t.False(t.cleanupPermitted())
	t.Equal("solo start: succeeded — Ctrl+C to close", t.heading())
}

func (t *ViewTestSuite) TestCleanup_CtrlCWhilePausedDoesNotPermit() {
	t.destroyThenRequestCleanup()
	t.press("ctrl+c")

	t.True(t.interrupted)
	t.False(t.cleanupPermitted())
}

func (t *ViewTestSuite) TestCleanup_WithoutPause() {
	t.show(nil, WithoutCleanupPause())
	t.destroyThenRequestCleanup()

	t.True(t.cleanupPermitted())
	t.Equal("solo start: cleaning up", t.heading())

	t.events(workFinished{})
	t.True(t.quit)
}

func (t *ViewTestSuite) TestCleanup_PermittedAtOnceWhenNothingIsDisplayed() {
	t.events(cleanupRequested{})

	t.True(t.cleanupPermitted())
	t.Empty(t.model.View().Content)

	t.events(workFinished{})
	t.True(t.quit)
}

func (t *ViewTestSuite) TestCleanup_ClosesWhenCleanupFails() {
	workErr := errors.New("permission denied")
	t.destroyThenRequestCleanup()
	t.press("c")
	t.events(workFinished{err: workErr})

	t.True(t.quit)
	t.Equal(workErr, t.view().Err())
}

func (t *ViewTestSuite) TestCleanup_StaysOpenWhenDestroyFails() {
	t.events(awaited("php-1"), workFinished{err: errors.New("destroy failed")})

	t.False(t.quit)
	t.False(t.cleanupPermitted())
	t.Equal("solo start: failed — Ctrl+C to close", t.heading())
}

func (t *ViewTestSuite) TestCleanup_WorkWaitsForPermission() {
	stateFile := filepath.Join(t.stateDirectory, "state")
	t.Require().NoError(os.WriteFile(stateFile, []byte("state"), 0600))

	t.show(func(awaitCleanup func()) error {
		awaitCleanup()

		return os.Remove(stateFile)
	})

	view := t.view()
	go view.runWork()
	t.Equal(queuedEvents{cleanupRequested{}}, view.queue.next())

	time.Sleep(50 * time.Millisecond)
	t.FileExists(stateFile)

	view.queue.permitCleanup()
	t.Equal(queuedEvents{workFinished{}}, view.queue.next())
	t.NoFileExists(stateFile)
}

func (t *ViewTestSuite) TestCleanup_RequestFollowsEarlierEvents() {
	t.show(func(awaitCleanup func()) error {
		for range 20 {
			t.eventManager.Publish(awaited("php-1"))
		}

		awaitCleanup()

		return nil
	})

	view := t.view()
	go view.runWork()

	var received queuedEvents
	for len(received) < 21 {
		queued, ok := view.queue.next().(queuedEvents)
		t.Require().True(ok)
		received = append(received, queued...)
	}

	t.Equal(cleanupRequested{}, received[20])
	view.queue.permitCleanup()
}

func (t *ViewTestSuite) TestSummary_Succeeded() {
	t.runToFinish(nil, workflowcommon.PreStartContainer, 0)

	teatest.RequireEqualOutput(t.T(), []byte(t.view().Summary()))
}

func (t *ViewTestSuite) TestSummary_FailedStep() {
	t.runToFinish(errors.New("work failed"), workflowcommon.PreStartContainer, 2)

	teatest.RequireEqualOutput(t.T(), []byte(t.view().Summary()))
}

func (t *ViewTestSuite) TestSummary_Timeout() {
	t.events(
		awaited("php-1", "web-1"),
		stepStarted("php-1", workflowcommon.PreStartContainer, "A"),
		workflowTimeout("php-1", workflowcommon.PreStartContainer),
		workflowTimeout("web-1", workflowcommon.FirstPreStartContainer),
		workFinished{err: errors.New("work failed")},
	)

	teatest.RequireEqualOutput(t.T(), []byte(t.view().Summary()))
}

func (t *ViewTestSuite) TestSummary_Warnings() {
	t.events(
		awaited("php-1", "web-1"),
		stepStarted("php-1", workflowcommon.PreStopContainer, "A"),
		stepComplete("php-1", workflowcommon.PreStopContainer, "A", 1),
		workflowComplete("php-1", workflowcommon.PreStopContainer, false),
		workflowTimeout("web-1", workflowcommon.PreStopContainer),
		workFinished{},
	)

	teatest.RequireEqualOutput(t.T(), []byte(t.view().Summary()))
}

func (t *ViewTestSuite) TestSummary_WithoutSteps() {
	t.events(
		awaited("php-1"),
		&wf.SkippedEvent{BaseWorkflowEvent: workflowEvent("php-1", workflowcommon.PreStartService), Successful: true},
		workFinished{},
	)

	teatest.RequireEqualOutput(t.T(), []byte(t.view().Summary()))
}

func (t *ViewTestSuite) TestSummary_Interrupted() {
	t.events(
		awaited("php-1", "web-1"),
		stepStarted("php-1", workflowcommon.PreStartContainer, "A"),
	)
	t.press("ctrl+c")

	teatest.RequireEqualOutput(t.T(), []byte(t.view().Summary()))
}
