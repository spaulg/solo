package app

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/test/mocks/host/infra/container"
	"github.com/spaulg/solo/test/mocks/logging"
)

const guardedContainer = "test-php-1"
const guardEntrypointPath = "/usr/local/sbin/solo"

func TestProjectControlGuardsTestSuite(t *testing.T) {
	suite.Run(t, new(ProjectControlGuardsTestSuite))
}

type ProjectControlGuardsTestSuite struct {
	suite.Suite

	soloCtx          *context.CliContext
	mockLogHandler   *logging.MockHandler
	mockOrchestrator *container.MockOrchestrator

	// calls records launching and waiting for a workflow, in order
	calls []string
}

func (t *ProjectControlGuardsTestSuite) SetupTest() {
	t.calls = nil
	t.mockOrchestrator = &container.MockOrchestrator{}

	// Only the messages a test expects may be logged
	t.mockLogHandler = &logging.MockHandler{}
	t.mockLogHandler.On("Enabled", mock.Anything, mock.Anything).Return(true)

	t.soloCtx = &context.CliContext{Logger: slog.New(t.mockLogHandler)}
}

// expectLaunch expects the workflow to be triggered in the container once.
func (t *ProjectControlGuardsTestSuite) expectLaunch(workflowName string, err error) {
	t.mockOrchestrator.
		On("StartCommand", guardedContainer, []string{guardEntrypointPath, "trigger-event", workflowName}).
		Run(func(_ mock.Arguments) {
			t.calls = append(t.calls, "launch "+workflowName)
		}).
		Return(err).
		Once()
}

// expectWarning expects one warning that names the container and the error.
func (t *ProjectControlGuardsTestSuite) expectWarning(message string, err error) {
	t.mockLogHandler.On("Handle", mock.Anything, mock.MatchedBy(func(record slog.Record) bool {
		attrs := make(map[string]string)
		record.Attrs(func(attr slog.Attr) bool {
			attrs[attr.Key] = attr.Value.String()
			return true
		})

		return record.Level == slog.LevelWarn &&
			record.Message == message &&
			attrs["container"] == guardedContainer &&
			attrs["error"] == err.Error()
	})).Return(nil).Once()
}

// waitReturning is the guard's callback, which waits for a workflow to finish.
func (t *ProjectControlGuardsTestSuite) waitReturning(err error) func(workflowcommon.WorkflowName) error {
	return func(workflowName workflowcommon.WorkflowName) error {
		t.calls = append(t.calls, "wait "+workflowName.String())
		return err
	}
}

func (t *ProjectControlGuardsTestSuite) assertExpectations(calls ...string) {
	t.Equal(calls, t.calls)
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockLogHandler.AssertNumberOfCalls(t.T(), "Handle", len(t.mockLogHandler.ExpectedCalls)-1)
}

func (t *ProjectControlGuardsTestSuite) TestStopGuard_Succeeds() {
	t.expectLaunch("pre_stop_container", nil)

	guard := stopGuard(t.mockOrchestrator, guardEntrypointPath, t.soloCtx)

	t.NoError(guard(guardedContainer, t.waitReturning(nil)))
	t.assertExpectations("launch pre_stop_container", "wait pre_stop_container")
}

func (t *ProjectControlGuardsTestSuite) TestStopGuard_WorkflowFails() {
	workflowErr := errors.New("mock workflow error")
	t.expectLaunch("pre_stop_container", nil)
	t.expectWarning("Pre-stop workflow did not complete successfully, continuing", workflowErr)

	guard := stopGuard(t.mockOrchestrator, guardEntrypointPath, t.soloCtx)

	t.NoError(guard(guardedContainer, t.waitReturning(workflowErr)))
	t.assertExpectations("launch pre_stop_container", "wait pre_stop_container")
}

func (t *ProjectControlGuardsTestSuite) TestStopGuard_LaunchFails() {
	launchErr := errors.New("mock launch error")
	t.expectLaunch("pre_stop_container", launchErr)

	guard := stopGuard(t.mockOrchestrator, guardEntrypointPath, t.soloCtx)

	t.ErrorIs(guard(guardedContainer, t.waitReturning(nil)), launchErr)
	t.assertExpectations("launch pre_stop_container")
}

func (t *ProjectControlGuardsTestSuite) TestDestroyGuard_Succeeds() {
	t.expectLaunch("pre_destroy_container", nil)

	guard := destroyGuard(t.mockOrchestrator, guardEntrypointPath, t.soloCtx)

	t.NoError(guard(guardedContainer, t.waitReturning(nil)))
	t.assertExpectations("launch pre_destroy_container", "wait pre_destroy_container")
}

func (t *ProjectControlGuardsTestSuite) TestDestroyGuard_WorkflowFails() {
	workflowErr := errors.New("mock workflow error")
	t.expectLaunch("pre_destroy_container", nil)
	t.expectWarning("Pre-destroy workflow did not complete successfully, continuing", workflowErr)

	guard := destroyGuard(t.mockOrchestrator, guardEntrypointPath, t.soloCtx)

	t.NoError(guard(guardedContainer, t.waitReturning(workflowErr)))
	t.assertExpectations("launch pre_destroy_container", "wait pre_destroy_container")
}

func (t *ProjectControlGuardsTestSuite) TestDestroyGuard_LaunchFails() {
	launchErr := errors.New("mock launch error")
	t.expectLaunch("pre_destroy_container", launchErr)

	guard := destroyGuard(t.mockOrchestrator, guardEntrypointPath, t.soloCtx)

	t.ErrorIs(guard(guardedContainer, t.waitReturning(nil)), launchErr)
	t.assertExpectations("launch pre_destroy_container")
}
