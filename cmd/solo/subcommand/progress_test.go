package subcommand

import (
	"bytes"
	gocontext "context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/views/workflow_progress"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/app/event_manager"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	"github.com/spaulg/solo/test/mocks/host/domain/compose"
	"github.com/spaulg/solo/test/mocks/logging"
)

const waitLimit = 10 * time.Second

func TestProgressTestSuite(t *testing.T) {
	suite.Run(t, new(ProgressTestSuite))
}

type ProgressTestSuite struct {
	suite.Suite

	soloCtx        *context.CliContext
	mockLogHandler *logging.MockHandler
	display        progressDisplay
	keys           *io.PipeWriter
	output         *bytes.Buffer

	// calls records what happened outside of the display, in order
	mu    sync.Mutex
	calls []string
}

func (t *ProgressTestSuite) SetupTest() {
	mockProject := &compose.MockProject{}
	mockProject.On("Name").Return("test")
	mockProject.On("ResolveStateDirectory", mock.Anything).Return(filepath.Join(t.T().TempDir(), "state"))

	t.mockLogHandler = &logging.MockHandler{}
	t.mockLogHandler.On("Enabled", mock.Anything, mock.Anything).Return(true)

	t.soloCtx = &context.CliContext{Project: mockProject, Logger: slog.New(t.mockLogHandler)}
	t.calls = nil
	t.output = &bytes.Buffer{}

	var input *io.PipeReader
	input, t.keys = io.Pipe()

	t.display = progressDisplay{
		eventManager:  event_manager.NewEventManager(),
		isInteractive: func() bool { return true },
		interrupt: func() error {
			t.record("interrupt")
			return nil
		},
		holdLogOutput: func() func() {
			t.record("hold logs")
			return func() { t.record("release logs") }
		},
		output: writerFunc(func(data []byte) (int, error) {
			t.record("summary")
			return t.output.Write(data)
		}),
		programOptions: []tea.ProgramOption{
			tea.WithInput(input),
			tea.WithOutput(io.Discard),
			tea.WithWindowSize(120, 30),
			tea.WithoutSignalHandler(),
		},
	}
}

func (t *ProgressTestSuite) TearDownTest() {
	_ = t.keys.Close()
}

type writerFunc func(data []byte) (int, error)

func (t writerFunc) Write(data []byte) (int, error) {
	return t(data)
}

func (t *ProgressTestSuite) record(call string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.calls = append(t.calls, call)
}

func (t *ProgressTestSuite) recorded() []string {
	t.mu.Lock()
	defer t.mu.Unlock()

	return append([]string(nil), t.calls...)
}

func (t *ProgressTestSuite) awaitContainers() {
	t.display.eventManager.Publish(&wf.ContainersAwaitedEvent{FullContainerNames: []string{"test-php-1"}})
}

// pressCtrlC presses the key after a delay, without waiting for it.
func (t *ProgressTestSuite) pressCtrlC(delay time.Duration) {
	keys := t.keys

	go func() {
		time.Sleep(delay)
		_, _ = keys.Write([]byte{3})
	}()
}

// run shows progress for the work, failing if it does not end.
func (t *ProgressTestSuite) run(work workflow_progress.Work, options ...workflow_progress.Option) error {
	result := make(chan error, 1)
	go func() {
		result <- t.display.run(t.soloCtx, "solo test", work, options...)
	}()

	select {
	case err := <-result:
		return err
	case <-time.After(waitLimit):
		t.FailNow("the display did not end")
		return nil
	}
}

func (t *ProgressTestSuite) TestRun_NotInteractive() {
	workErr := errors.New("work failed")
	t.display.isInteractive = func() bool { return false }

	err := t.run(func(awaitCleanup func()) error {
		t.awaitContainers()
		awaitCleanup()
		t.record("work")

		return workErr
	})

	t.Equal(workErr, err)
	t.Equal([]string{"work"}, t.recorded())
	t.Empty(t.output.String())
}

func (t *ProgressTestSuite) TestRun_NothingToWaitFor() {
	err := t.run(func(_ func()) error {
		t.record("work")
		return nil
	})

	t.NoError(err)
	t.Equal([]string{"hold logs", "work", "release logs"}, t.recorded())
	t.Empty(t.output.String())
}

func (t *ProgressTestSuite) TestRun_PrintsSummaryAfterSuccess() {
	t.NoError(t.runUntilClosed(nil))

	t.Equal([]string{"hold logs", "work", "release logs", "summary"}, t.recorded())
	t.Contains(t.output.String(), "solo test: succeeded")
	t.Contains(t.output.String(), "php-1")
}

func (t *ProgressTestSuite) TestRun_PrintsSummaryAfterFailure() {
	workErr := errors.New("work failed")
	t.Equal(workErr, t.runUntilClosed(workErr))

	t.Equal([]string{"hold logs", "work", "release logs", "summary"}, t.recorded())
	t.Contains(t.output.String(), "solo test: failed")
}

// runUntilClosed runs work that finishes at once, then closes the display.
func (t *ProgressTestSuite) runUntilClosed(workErr error) error {
	return t.run(func(_ func()) error {
		t.awaitContainers()
		t.record("work")

		t.pressCtrlC(300 * time.Millisecond)

		return workErr
	})
}

func (t *ProgressTestSuite) TestRun_InterruptedByCtrlC() {
	release := make(chan struct{})
	defer close(release)

	err := t.run(func(_ func()) error {
		t.awaitContainers()
		t.pressCtrlC(0)
		<-release

		return nil
	})

	t.Equal(errInterrupted, err)
	t.Equal([]string{"hold logs", "release logs", "interrupt"}, withoutSummary(t.recorded()))
	t.Equal("interrupt", t.recorded()[len(t.recorded())-1])
}

func (t *ProgressTestSuite) TestRun_InterruptedWhilePausedForCleanup() {
	cleaned := make(chan struct{})

	err := t.run(func(awaitCleanup func()) error {
		t.awaitContainers()

		t.pressCtrlC(200 * time.Millisecond)

		awaitCleanup()
		close(cleaned)

		return nil
	})

	t.Equal(errInterrupted, err)
	t.Equal([]string{"hold logs", "release logs", "summary", "interrupt"}, t.recorded())
	t.Contains(t.output.String(), "solo test: interrupted")

	select {
	case <-cleaned:
		t.Fail("cleanup must not be permitted")
	case <-time.After(100 * time.Millisecond):
	}
}

func (t *ProgressTestSuite) TestRun_ClosedBeforeWorkFinished() {
	release := make(chan struct{})
	defer close(release)

	// Bubble Tea turns SIGTERM into a message to quit, without an error
	t.display.programOptions = append(t.display.programOptions, tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg {
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return tea.QuitMsg{}
		}

		return msg
	}))

	err := t.run(func(_ func()) error {
		t.pressCtrlC(0)
		<-release

		return nil
	})

	t.Equal(errInterrupted, err)
	t.Contains(t.recorded(), "interrupt")
}

func (t *ProgressTestSuite) TestRun_CleanupWithoutPause() {
	err := t.run(func(awaitCleanup func()) error {
		t.awaitContainers()
		awaitCleanup()
		t.record("cleanup")

		return nil
	}, workflow_progress.WithoutCleanupPause())

	t.NoError(err)
	t.Equal([]string{"hold logs", "cleanup", "release logs", "summary"}, t.recorded())
}

func (t *ProgressTestSuite) expectDisplayFailureLogged() {
	t.mockLogHandler.On("Handle", mock.Anything, mock.MatchedBy(func(record slog.Record) bool {
		return record.Level == slog.LevelWarn && record.Message == "Progress display failed, continuing without it"
	})).Return(nil).Once()
}

func (t *ProgressTestSuite) TestRun_DisplayCannotStart() {
	workErr := errors.New("work failed")
	ctx, cancel := gocontext.WithCancel(gocontext.Background())
	cancel()

	t.display.programOptions = append(t.display.programOptions, tea.WithContext(ctx))
	t.expectDisplayFailureLogged()

	err := t.run(func(awaitCleanup func()) error {
		t.awaitContainers()
		awaitCleanup()
		t.record("work")

		return workErr
	})

	t.Equal(workErr, err)
	t.Equal([]string{"hold logs", "release logs", "work"}, sorted(t.recorded()))
	t.mockLogHandler.AssertExpectations(t.T())
}

func (t *ProgressTestSuite) TestRun_DisplayFailsWhileOpen() {
	ctx, cancel := gocontext.WithCancel(gocontext.Background())
	defer cancel()

	t.display.programOptions = append(t.display.programOptions, tea.WithContext(ctx))
	t.expectDisplayFailureLogged()

	err := t.run(func(awaitCleanup func()) error {
		t.awaitContainers()
		cancel()

		// More than the display can hold
		for range 1000 {
			t.awaitContainers()
		}

		awaitCleanup()
		t.record("work")

		return nil
	})

	t.NoError(err)
	t.Equal([]string{"hold logs", "release logs", "work"}, sorted(t.recorded()))
	t.mockLogHandler.AssertExpectations(t.T())
}

func withoutSummary(calls []string) []string {
	var others []string
	for _, call := range calls {
		if call != "summary" {
			others = append(others, call)
		}
	}

	return others
}

// sorted moves the work to the end, for when it runs alongside the rest.
func sorted(calls []string) []string {
	var others, work []string
	for _, call := range calls {
		if call == "work" {
			work = append(work, call)
		} else {
			others = append(others, call)
		}
	}

	return append(others, work...)
}
