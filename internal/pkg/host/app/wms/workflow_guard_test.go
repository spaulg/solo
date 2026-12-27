package wms

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/config"
	"github.com/spaulg/solo/test"
	"github.com/spaulg/solo/test/mocks/host/app/events"
	"github.com/spaulg/solo/test/mocks/host/domain/compose"
	"github.com/spaulg/solo/test/mocks/logging"
)

// recordMatches reports whether the record has the given message and
// every expected attribute key with the expected string value.
func recordMatches(record slog.Record, message string, attrs map[string]string) bool {
	if record.Message != message {
		return false
	}

	found := 0
	record.Attrs(func(attr slog.Attr) bool {
		if expected, ok := attrs[attr.Key]; ok && attr.Value.String() == expected {
			found++
		}

		return true
	})

	return found == len(attrs)
}

func TestWorkflowGuardTestSuite(t *testing.T) {
	suite.Run(t, new(WorkflowGuardTestSuite))
}

type WorkflowGuardTestSuite struct {
	suite.Suite

	mockLogger       *slog.Logger
	mockEventManager *events.MockEventManager
	mockConfig       *domain.Config
	mockProject      *compose.MockProject
	mockLogHandler   *logging.MockHandler
}

func (t *WorkflowGuardTestSuite) SetupTest() {
	t.mockEventManager = &events.MockEventManager{}
	t.mockProject = &compose.MockProject{}
	t.mockProject.On("GetMaxWorkflowTimeout", "first_pre_execute_container").Return(30 * time.Second)

	t.mockLogHandler = &logging.MockHandler{}
	t.mockLogger = slog.New(t.mockLogHandler)

	t.mockConfig = &domain.Config{
		Entrypoint: config.EntrypointConfig{
			HostEntrypointPath: test.GetTestDataFilePath("entrypoint.sh"),
		},
		Workflow: config.WorkflowConfig{
			Grpc: config.GrpcConfig{
				ServerPort: 0,
			},
		},
	}
}

func (t *WorkflowGuardTestSuite) TestWorkflowCompleteOrSkippedEvents() {
	t.mockLogHandler.On("Enabled", context.Background(), mock.Anything).Return(true)
	t.mockLogHandler.On("Handle", context.Background(), mock.Anything).Return(nil)

	guard := NewWorkflowGuard(
		t.mockLogger,
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		time.Now,
		[]workflowcommon.WorkflowName{workflowcommon.FirstPreExecuteContainer},
		[]string{"test_container1", "test_container2"},
	)

	guard.Publish(&wf.CompleteEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			ServiceName:       "test-service",
			ContainerName:     "container1",
			FullContainerName: "test_container1",
			WorkflowName:      workflowcommon.FirstPreExecuteContainer,
		},
		Successful: true,
	})

	guard.Publish(&wf.SkippedEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			ServiceName:       "test-service",
			ContainerName:     "container2",
			FullContainerName: "test_container2",
			WorkflowName:      workflowcommon.FirstPreExecuteContainer,
		},
		Successful: true,
	})

	err := guard.Wait(func(_ string, guardCallback func(name workflowcommon.WorkflowName) error) error {
		return guardCallback(workflowcommon.FirstPreExecuteContainer)
	})

	t.NoError(err)
	t.mockLogHandler.AssertExpectations(t.T())
}

func (t *WorkflowGuardTestSuite) TestWorkflowEventWithUnrecognisedEventType() {
	guard := NewWorkflowGuard(
		t.mockLogger,
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		time.Now,
		[]workflowcommon.WorkflowName{workflowcommon.FirstPreExecuteContainer},
		[]string{"test_container1"},
	)

	guard.Publish(&wf.ErrorEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			ServiceName:       "test-service",
			ContainerName:     "container1",
			FullContainerName: "test_container1",
			WorkflowName:      workflowcommon.PreExecuteContainer,
		},
	})

	t.mockLogHandler.AssertExpectations(t.T())
}

func (t *WorkflowGuardTestSuite) TestWorkflowEventWithUnrecognisedWorkflow() {
	t.mockLogHandler.On("Enabled", context.Background(), mock.Anything).Return(true)

	t.mockLogHandler.On("Handle", context.Background(), mock.MatchedBy(func(record slog.Record) bool {
		return recordMatches(record, "Received event completed", map[string]string{"workflow": "pre_execute_container", "container": "test_container1"})
	})).Return(nil)

	t.mockLogHandler.On("Handle", context.Background(), mock.MatchedBy(func(record slog.Record) bool {
		return recordMatches(record, "Workflow not registered for workflow guard", map[string]string{"workflow": "pre_execute_container"})
	})).Return(nil)

	guard := NewWorkflowGuard(
		t.mockLogger,
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		time.Now,
		[]workflowcommon.WorkflowName{workflowcommon.FirstPreExecuteContainer},
		[]string{"test_container1"},
	)

	guard.Publish(&wf.CompleteEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			ServiceName:       "test-service",
			ContainerName:     "container1",
			FullContainerName: "test_container1",
			WorkflowName:      workflowcommon.PreExecuteContainer,
		},
		Successful: true,
	})

	t.mockLogHandler.AssertExpectations(t.T())
}

func (t *WorkflowGuardTestSuite) TestWorkflowEventWithUnrecognisedContainer() {
	t.mockLogHandler.On("Enabled", context.Background(), mock.Anything).Return(true)

	t.mockLogHandler.On("Handle", context.Background(), mock.MatchedBy(func(record slog.Record) bool {
		return recordMatches(record, "Received event completed", map[string]string{"workflow": "first_pre_execute_container", "container": "test_container2"})
	})).Return(nil)

	t.mockLogHandler.On("Handle", context.Background(), mock.MatchedBy(func(record slog.Record) bool {
		return recordMatches(record, "Container not registered for workflow guard or channel already closed", map[string]string{"container": "test_container2"})
	})).Return(nil)

	guard := NewWorkflowGuard(
		t.mockLogger,
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		time.Now,
		[]workflowcommon.WorkflowName{workflowcommon.FirstPreExecuteContainer},
		[]string{"test_container1"},
	)

	guard.Publish(&wf.CompleteEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			ServiceName:       "test-service",
			ContainerName:     "container2",
			FullContainerName: "test_container2",
			WorkflowName:      workflowcommon.FirstPreExecuteContainer,
		},
		Successful: true,
	})

	t.mockLogHandler.AssertExpectations(t.T())
}

func (t *WorkflowGuardTestSuite) TestWaitWithUnrecognisedWorkflow() {
	t.mockLogHandler.On("Enabled", context.Background(), mock.Anything).Return(true)

	t.mockLogHandler.On("Handle", context.Background(), mock.MatchedBy(func(record slog.Record) bool {
		return recordMatches(record, "Cannot wait for workflow to complete as this is not mapped", map[string]string{"workflow": "pre_execute_container"})
	})).Return(nil)

	t.mockLogHandler.On("Handle", context.Background(), mock.MatchedBy(func(record slog.Record) bool {
		return recordMatches(record, "Error waiting for container", map[string]string{"container": "test_container1", "error": "unrecognised workflow pre_execute_container"})
	})).Return(nil)

	t.mockLogHandler.On("Handle", context.Background(), mock.MatchedBy(func(record slog.Record) bool {
		return recordMatches(record, "Encountered errors while waiting for containers", map[string]string{"count": "1", "errors": "[unrecognised workflow pre_execute_container]"})
	})).Return(nil)

	guard := NewWorkflowGuard(
		t.mockLogger,
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		time.Now,
		[]workflowcommon.WorkflowName{workflowcommon.FirstPreExecuteContainer},
		[]string{"test_container1"},
	)

	err := guard.Wait(func(_ string, guardCallback func(name workflowcommon.WorkflowName) error) error {
		return guardCallback(workflowcommon.PreExecuteContainer)
	})

	t.ErrorContains(err, "encountered errors while waiting for containers")
	t.ErrorContains(err, "[unrecognised workflow pre_execute_container]")
}

// newTimeoutGuard returns a guard for pre_execute_container, which times out after
// the given duration, and a function that returns the events the guard has published.
func (t *WorkflowGuardTestSuite) newTimeoutGuard(
	timeout time.Duration,
	now time.Time,
	containers ...string,
) (*WorkflowGuard, func() []any) {
	t.mockLogHandler.On("Enabled", context.Background(), mock.Anything).Return(true)
	t.mockLogHandler.On("Handle", context.Background(), mock.Anything).Return(nil)
	t.mockProject.On("GetMaxWorkflowTimeout", "pre_execute_container").Return(timeout)
	t.mockProject.On("Name").Return("test_project")

	var lock sync.Mutex
	var published []any

	t.mockEventManager.On("Publish", mock.Anything).Run(func(args mock.Arguments) {
		lock.Lock()
		defer lock.Unlock()

		published = append(published, args.Get(0))
	}).Return()

	guard := NewWorkflowGuard(
		t.mockLogger,
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		func() time.Time { return now },
		[]workflowcommon.WorkflowName{workflowcommon.PreExecuteContainer},
		containers,
	)

	return guard, func() []any {
		lock.Lock()
		defer lock.Unlock()

		return published
	}
}

func (t *WorkflowGuardTestSuite) waitForPreExecute(guard *WorkflowGuard) error {
	return guard.Wait(func(_ string, guardCallback func(name workflowcommon.WorkflowName) error) error {
		return guardCallback(workflowcommon.PreExecuteContainer)
	})
}

func (t *WorkflowGuardTestSuite) TestWait_TimeoutPublishesTimedOutEvent() {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	// The first container has started the workflow and the others have never reported
	guard, published := t.newTimeoutGuard(10*time.Millisecond, now, "test_project-php-1", "test_project-php-2", "custom_name")
	guard.Publish(&wf.StartedEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			WorkflowName:      workflowcommon.PreExecuteContainer,
			FullContainerName: "test_project-php-1",
		},
	})

	err := t.waitForPreExecute(guard)

	t.EqualError(err, "encountered errors while waiting for containers: "+
		"[provisioning timer expired provisioning timer expired provisioning timer expired]")

	t.ElementsMatch([]any{
		&wf.TimedOutEvent{BaseWorkflowEvent: wf.BaseWorkflowEvent{
			OccurredAt:        now,
			ContainerName:     "php-1",
			FullContainerName: "test_project-php-1",
			WorkflowName:      workflowcommon.PreExecuteContainer,
		}},
		&wf.TimedOutEvent{BaseWorkflowEvent: wf.BaseWorkflowEvent{
			OccurredAt:        now,
			ContainerName:     "php-2",
			FullContainerName: "test_project-php-2",
			WorkflowName:      workflowcommon.PreExecuteContainer,
		}},
		&wf.TimedOutEvent{BaseWorkflowEvent: wf.BaseWorkflowEvent{
			OccurredAt:        now,
			ContainerName:     "custom_name",
			FullContainerName: "custom_name",
			WorkflowName:      workflowcommon.PreExecuteContainer,
		}},
	}, published())
}

func (t *WorkflowGuardTestSuite) TestWait_CompletionInTimePublishesNothing() {
	guard, published := t.newTimeoutGuard(30*time.Second, time.Now(), "test_project-php-1")
	guard.Publish(&wf.CompleteEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			WorkflowName:      workflowcommon.PreExecuteContainer,
			FullContainerName: "test_project-php-1",
		},
		Successful: true,
	})

	t.NoError(t.waitForPreExecute(guard))
	t.Empty(published())
}
