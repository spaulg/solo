package wms

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	commonworkflow "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	compose_types "github.com/spaulg/solo/internal/pkg/host/domain/compose"
	"github.com/spaulg/solo/internal/pkg/host/domain/config"
	events2 "github.com/spaulg/solo/internal/pkg/host/domain/events"
	"github.com/spaulg/solo/internal/pkg/host/infra/grpc/service_definitions/wfsession"
	"github.com/spaulg/solo/test"
	"github.com/spaulg/solo/test/mocks/host/app/events"
	"github.com/spaulg/solo/test/mocks/host/app/wms"
	"github.com/spaulg/solo/test/mocks/host/domain/compose"
	"github.com/spaulg/solo/test/mocks/host/infra/grpc/service_definitions"
	"github.com/spaulg/solo/test/mocks/logging"
)

func TestWorkflowRunnerTestSuite(t *testing.T) {
	suite.Run(t, new(WorkflowRunnerTestSuite))
}

type WorkflowRunnerTestSuite struct {
	suite.Suite

	mockProject         *compose.MockProject
	mockConfig          *domain.Config
	mockLogHandler      *logging.MockHandler
	mockEventManager    *events.MockEventManager
	mockWorkflowFactory *wms.MockWorkflowFactory

	mockWorkflowOrchestrator *wms.MockWorkflow
	workflowSession          *service_definitions.MockWorkflowSession

	hasServiceWorkflowRun        bool
	hasServiceWorkflowRunError   error
	hasFirstContainerWorkflowRun bool

	// now is the time given by the runner's clock
	now       time.Time
	published []publishedEvent
}

type publishedEvent struct {
	event events2.Event
	// at is the time given by the runner's clock when the event was published
	at time.Time
}

func (t *WorkflowRunnerTestSuite) SetupTest() {
	t.mockProject = &compose.MockProject{}
	t.mockWorkflowOrchestrator = &wms.MockWorkflow{}
	t.mockEventManager = &events.MockEventManager{}
	t.mockWorkflowFactory = &wms.MockWorkflowFactory{}
	t.workflowSession = &service_definitions.MockWorkflowSession{}
	t.mockLogHandler = &logging.MockHandler{}
	t.mockLogHandler.On("Enabled", mock.Anything, mock.Anything).Return(true)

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

	NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	t.hasServiceWorkflowRun = false
	t.hasServiceWorkflowRunError = nil
	t.hasFirstContainerWorkflowRun = false
	t.now = time.Time{}
	t.published = nil
}

func (t *WorkflowRunnerTestSuite) clock() time.Time {
	return t.now
}

func (t *WorkflowRunnerTestSuite) testWorkflowExecFor(wfName commonworkflow.WorkflowName, exitCode uint8) {
	t.workflowSession.On("HasServiceWorkflowRun", "test_service").Return(t.hasServiceWorkflowRun, t.hasServiceWorkflowRunError)
	t.workflowSession.On("HasFirstContainerWorkflowRun").Return(t.hasFirstContainerWorkflowRun)
	t.workflowSession.On("MarkCompletion").Return(nil)

	t.workflowSession.On("GetServiceName").Return("test_service")
	t.workflowSession.On("GetContainerName").Return("service-1")
	t.workflowSession.On("GetFullContainerName").Return("test_service-1")
	t.workflowSession.On("GetWorkflowName").Return(wfName)

	if t.hasServiceWorkflowRun || t.hasFirstContainerWorkflowRun {
		t.mockEventManager.On("Publish", &wf.SkippedEvent{
			BaseWorkflowEvent: wf.BaseWorkflowEvent{
				ServiceName:       "test_service",
				ContainerName:     "service-1",
				FullContainerName: "test_service-1",
				WorkflowName:      wfName,
			},
			Successful: true,
		}).Return()

		t.mockServiceWorkflow(wfName)

		return
	}

	t.workflowSession.On("GetWorkingDirectory").Return("/", nil)

	t.mockEventManager.On("Publish", &wf.StartedEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			ServiceName:       "test_service",
			ContainerName:     "service-1",
			FullContainerName: "test_service-1",
			WorkflowName:      wfName,
		},
	}).Return()

	t.mockWorkflowFactory.On(
		"Make",
		mock.Anything,
		mock.Anything,
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).Return(t.mockWorkflowOrchestrator, nil)

	t.mockWorkflowOrchestrator.On("StepIterator").Return(func(yield func(wf.Step) bool) {
		step := &wms.MockStep{}
		step.On("GetID").Return("12345")
		step.On("GetName").Return("test")
		step.On("GetCommand").Return("/bin/sh")
		step.On("GetArguments").Return([]string{"-c", "echo \"Hello World\""})
		step.On("GetWorkingDirectory").Return("/")
		step.On("GetShell").Return("/bin/sh")

		step.On(
			"Trigger",
			mock.AnythingOfType("StepTriggerFunc"),
			mock.AnythingOfType("StepProgressFunc"),
			mock.AnythingOfType("StepCompleteFunc"),
		).Run(func(args mock.Arguments) {
			// trigger
			t.mockEventManager.On("Publish", &wf.StepStartedEvent{
				BaseWorkflowEvent: wf.BaseWorkflowEvent{
					ServiceName:       "test_service",
					ContainerName:     "service-1",
					FullContainerName: "test_service-1",
					WorkflowName:      wfName,
				},
				StepID:    "12345",
				Name:      "test",
				Command:   "/bin/sh",
				Arguments: []string{"-c", "echo \"Hello World\""},
				Cwd:       "/",
				Shell:     "/bin/sh",
			}).Return()

			t.workflowSession.On("RunCommand", &wfsession.RunCommandRequest{
				Command:          "/bin/sh",
				Arguments:        []string{"-c", "echo \"Hello World\""},
				WorkingDirectory: "/",
			}).Return(nil)

			trigger, ok := args.Get(0).(wf.StepTriggerFunc)
			t.True(ok)

			err := trigger()
			t.Nil(err)

			// progress
			t.workflowSession.On("RecvCommandResponse").Return(&wfsession.CommandResponse{
				Stdout:   "Hello World",
				Stderr:   "",
				ExitCode: &exitCode,
			}, nil)

			t.mockEventManager.On("Publish", &wf.StepOutputEvent{
				BaseWorkflowEvent: wf.BaseWorkflowEvent{
					ServiceName:       "test_service",
					ContainerName:     "service-1",
					FullContainerName: "test_service-1",
					WorkflowName:      wfName,
				},
				StepID: "12345",
				Stdout: "Hello World",
				Stderr: "",
			}).Return()

			progress, ok := args.Get(1).(wf.StepProgressFunc)
			t.True(ok)

			exitCodePtr, err := progress()
			t.Nil(err)

			// completion
			t.mockEventManager.On("Publish", &wf.StepCompleteEvent{
				BaseWorkflowEvent: wf.BaseWorkflowEvent{
					ServiceName:       "test_service",
					ContainerName:     "service-1",
					FullContainerName: "test_service-1",
					WorkflowName:      wfName,
				},
				StepID:    "12345",
				Command:   "/bin/sh",
				Arguments: []string{"-c", "echo \"Hello World\""},
				Cwd:       "/",
				Shell:     "/bin/sh",
				ExitCode:  uint8(exitCode), // nolint:gosec
			}).Return()

			complete, ok := args.Get(2).(wf.StepCompleteFunc)
			t.True(ok)

			err = complete(*exitCodePtr)
			t.Nil(err)
		}).Return(nil)

		yield(step)
	})

	t.mockEventManager.On("Publish", &wf.CompleteEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			ServiceName:       "test_service",
			ContainerName:     "service-1",
			FullContainerName: "test_service-1",
			WorkflowName:      wfName,
		},
		Successful: exitCode == 0,
	}).Return()
}

func (t *WorkflowRunnerTestSuite) TestServiceWorkflowRun() {
	t.hasServiceWorkflowRun = true
	t.hasServiceWorkflowRunError = nil
	t.hasFirstContainerWorkflowRun = false

	t.testWorkflowExecFor(commonworkflow.FirstPreExecuteContainer, 0)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestContainerWorkflowRun() {
	t.hasServiceWorkflowRun = false
	t.hasServiceWorkflowRunError = nil
	t.hasFirstContainerWorkflowRun = true

	t.testWorkflowExecFor(commonworkflow.FirstPreExecuteContainer, 0)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestFirstPreExecuteZeroWorkflowStepTrigger() {
	t.testWorkflowExecFor(commonworkflow.FirstPreExecuteContainer, 0)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPreExecuteZeroWorkflowStepTrigger() {
	t.testWorkflowExecFor(commonworkflow.PreExecuteContainer, 0)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPostExecuteZeroWorkflowStepTrigger() {
	t.testWorkflowExecFor(commonworkflow.PostExecuteContainer, 0)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPreStopZeroWorkflowStepTrigger() {
	t.testWorkflowExecFor(commonworkflow.PreStopContainer, 0)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPreDestroyZeroWorkflowStepTrigger() {
	t.testWorkflowExecFor(commonworkflow.PreDestroyContainer, 0)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestFirstPreExecuteNonZeroWorkflowStepTrigger() {
	t.testWorkflowExecFor(commonworkflow.FirstPreExecuteContainer, 10)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPreExecuteNonZeroWorkflowStepTrigger() {
	t.testWorkflowExecFor(commonworkflow.PreExecuteContainer, 10)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPostExecuteNonZeroWorkflowStepTrigger() {
	t.testWorkflowExecFor(commonworkflow.PostExecuteContainer, 10)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPreStopNonZeroWorkflowStepTrigger() {
	t.testWorkflowExecFor(commonworkflow.PreStopContainer, 10)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPreDestroyNonZeroWorkflowStepTrigger() {
	t.testWorkflowExecFor(commonworkflow.PreDestroyContainer, 10)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.NoError(err)

	t.workflowSession.AssertExpectations(t.T())
	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) testServerRecvErrorFor(wfName commonworkflow.WorkflowName) {
	t.workflowSession.On("GetServiceName").Return("test_service")
	t.workflowSession.On("GetContainerName").Return("service-1")
	t.workflowSession.On("GetFullContainerName").Return("test_service-1")
	t.workflowSession.On("GetWorkflowName").Return(wfName)
	t.workflowSession.On("GetWorkingDirectory").Return("/", nil)

	t.workflowSession.On("HasServiceWorkflowRun", "test_service").Return(false, nil)
	t.workflowSession.On("HasFirstContainerWorkflowRun").Return(false)
	t.workflowSession.On("MarkCompletion").Return(nil)

	t.mockEventManager.On("Publish", &wf.StartedEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			ServiceName:       "test_service",
			ContainerName:     "service-1",
			FullContainerName: "test_service-1",
			WorkflowName:      wfName,
		},
	}).Return()

	t.mockWorkflowFactory.On(
		"Make",
		mock.Anything,
		mock.Anything,
		mock.Anything,
		mock.Anything,
		mock.Anything,
	).Return(t.mockWorkflowOrchestrator, nil)

	t.mockWorkflowOrchestrator.On("StepIterator").Return(func(yield func(wf.Step) bool) {
		step := &wms.MockStep{}
		step.On("GetID").Return("12345")
		step.On("GetName").Return("test")
		step.On("GetCommand").Return("/bin/sh")
		step.On("GetArguments").Return([]string{"-c", "echo \"Hello World\""})
		step.On("GetWorkingDirectory").Return("/")
		step.On("GetShell").Return("/bin/sh")

		step.On(
			"Trigger",
			mock.AnythingOfType("StepTriggerFunc"),
			mock.AnythingOfType("StepProgressFunc"),
			mock.AnythingOfType("StepCompleteFunc"),
		).Run(func(args mock.Arguments) {
			// trigger
			t.mockEventManager.On("Publish", &wf.StepStartedEvent{
				BaseWorkflowEvent: wf.BaseWorkflowEvent{
					ServiceName:       "test_service",
					ContainerName:     "service-1",
					FullContainerName: "test_service-1",
					WorkflowName:      wfName,
				},
				StepID:    "12345",
				Name:      "test",
				Command:   "/bin/sh",
				Arguments: []string{"-c", "echo \"Hello World\""},
				Cwd:       "/",
				Shell:     "/bin/sh",
			}).Return()

			t.workflowSession.On("RunCommand", &wfsession.RunCommandRequest{
				Command:          "/bin/sh",
				Arguments:        []string{"-c", "echo \"Hello World\""},
				WorkingDirectory: "/",
			}).Return(nil)

			trigger, ok := args.Get(0).(wf.StepTriggerFunc)
			t.True(ok)

			err := trigger()
			t.Nil(err)

			// progress
			t.workflowSession.On("RecvCommandResponse").Return(nil, errors.New("mock recv error"))

			progress, ok := args.Get(1).(wf.StepProgressFunc)
			t.True(ok)

			_, err = progress()
			t.Error(err)
		}).Return(errors.New("mock recv error"))

		yield(step)
	})

	t.mockEventManager.On("Publish", &wf.ErrorEvent{
		BaseWorkflowEvent: wf.BaseWorkflowEvent{
			ServiceName:       "test_service",
			ContainerName:     "service-1",
			FullContainerName: "test_service-1",
			WorkflowName:      wfName,
		},
		Err: errors.New("mock recv error"),
	}).Return()
}

func (t *WorkflowRunnerTestSuite) TestFirstPreExecuteRecvError() {
	t.testServerRecvErrorFor(commonworkflow.FirstPreExecuteContainer)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.Error(err)

	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPreExecuteRecvError() {
	t.testServerRecvErrorFor(commonworkflow.PreExecuteContainer)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.Error(err)

	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPostExecuteRecvError() {
	t.testServerRecvErrorFor(commonworkflow.PostExecuteContainer)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.Error(err)

	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPreStopRecvError() {
	t.testServerRecvErrorFor(commonworkflow.PreStopContainer)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.Error(err)

	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

func (t *WorkflowRunnerTestSuite) TestPreDestroyRecvError() {
	t.testServerRecvErrorFor(commonworkflow.PreDestroyContainer)

	workflowService := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		t.mockWorkflowFactory,
		t.clock,
	)

	err := workflowService.RunWorkflow(t.workflowSession)
	t.Error(err)

	t.mockEventManager.AssertExpectations(t.T())
	t.mockWorkflowFactory.AssertExpectations(t.T())
	t.mockWorkflowOrchestrator.AssertExpectations(t.T())
}

// mockServiceWorkflow defines the steps of a workflow for the test service.
func (t *WorkflowRunnerTestSuite) mockServiceWorkflow(wfName commonworkflow.WorkflowName, steps ...domain.WorkflowStep) {
	mockServiceConfig := &compose.MockServiceConfig{}
	mockServiceConfig.On("GetServiceWorkflow", wfName.String()).
		Return(compose_types.NewServiceWorkflowConfig(steps, nil, nil))

	mockServices := &compose.MockServices{}
	mockServices.On("GetService", "test_service").Return(mockServiceConfig)

	t.mockProject.On("Services").Return(mockServices)
}

// runRecorded runs a workflow with real steps, recording the events it publishes.
func (t *WorkflowRunnerTestSuite) runRecorded(wfName commonworkflow.WorkflowName) error {
	t.now = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	t.workflowSession.On("GetServiceName").Return("test_service")
	t.workflowSession.On("GetContainerName").Return("service-1")
	t.workflowSession.On("GetFullContainerName").Return("test_service-1")
	t.workflowSession.On("GetWorkflowName").Return(wfName)
	t.workflowSession.On("GetWorkingDirectory").Run(t.advanceClock).Return("/", nil)
	t.workflowSession.On("HasServiceWorkflowRun", "test_service").Return(t.hasServiceWorkflowRun, nil)
	t.workflowSession.On("HasFirstContainerWorkflowRun").Return(t.hasFirstContainerWorkflowRun)
	t.workflowSession.On("RunCommand", mock.Anything).Run(t.advanceClock).Return(nil)
	t.workflowSession.On("MarkCompletion").Return(nil)

	t.mockEventManager.On("Publish", mock.Anything).Run(func(args mock.Arguments) {
		t.published = append(t.published, publishedEvent{event: args.Get(0), at: t.now})
	}).Return()

	workflowRunner := NewWorkflowRunner(
		t.mockConfig,
		t.mockProject,
		t.mockEventManager,
		NewWorkflowFactory(),
		t.clock,
	)

	return workflowRunner.RunWorkflow(t.workflowSession)
}

func (t *WorkflowRunnerTestSuite) advanceClock(_ mock.Arguments) {
	t.now = t.now.Add(time.Second)
}

func (t *WorkflowRunnerTestSuite) publishedTypes() []string {
	types := make([]string, 0, len(t.published))
	for _, published := range t.published {
		types = append(types, fmt.Sprintf("%T", published.event))
	}

	return types
}

func (t *WorkflowRunnerTestSuite) assertPublishedTimes() {
	for _, published := range t.published {
		var occurredAt time.Time

		switch e := published.event.(type) {
		case *wf.StartedEvent:
			occurredAt = e.OccurredAt
		case *wf.StepStartedEvent:
			occurredAt = e.OccurredAt
		case *wf.StepOutputEvent:
			occurredAt = e.OccurredAt
		case *wf.StepCompleteEvent:
			occurredAt = e.OccurredAt
		case *wf.CompleteEvent:
			occurredAt = e.OccurredAt
		case *wf.SkippedEvent:
			occurredAt = e.OccurredAt
		case *wf.ErrorEvent:
			occurredAt = e.OccurredAt
		default:
			t.Failf("Unexpected event", "%T", published.event)
		}

		t.Equal(published.at, occurredAt, "%T", published.event)
	}
}

func (t *WorkflowRunnerTestSuite) TestRunWorkflow_EventsHaveTimeTheyWerePublished() {
	exitCode := uint8(0)

	t.mockServiceWorkflow(
		commonworkflow.PreExecuteContainer,
		compose_types.WorkflowStep{NameValue: "test", RunValue: "echo test"},
	)

	t.workflowSession.On("RecvCommandResponse").Run(t.advanceClock).
		Return(&wfsession.CommandResponse{Stdout: "test"}, nil).Once()
	t.workflowSession.On("RecvCommandResponse").Run(t.advanceClock).
		Return(&wfsession.CommandResponse{ExitCode: &exitCode}, nil).Once()

	t.NoError(t.runRecorded(commonworkflow.PreExecuteContainer))

	t.Equal([]string{
		"*wf.StartedEvent",
		"*wf.StepStartedEvent",
		"*wf.StepOutputEvent",
		"*wf.StepOutputEvent",
		"*wf.StepCompleteEvent",
		"*wf.CompleteEvent",
	}, t.publishedTypes())
	t.assertPublishedTimes()
}

func (t *WorkflowRunnerTestSuite) TestRunWorkflow_RecvErrorPublishedAfterStepStarted() {
	t.mockServiceWorkflow(
		commonworkflow.PreExecuteContainer,
		compose_types.WorkflowStep{NameValue: "test", RunValue: "echo test"},
	)

	recvErr := errors.New("mock recv error")
	t.workflowSession.On("RecvCommandResponse").Run(t.advanceClock).Return(nil, recvErr)

	t.ErrorIs(t.runRecorded(commonworkflow.PreExecuteContainer), recvErr)

	t.Require().Equal([]string{
		"*wf.StartedEvent",
		"*wf.StepStartedEvent",
		"*wf.ErrorEvent",
	}, t.publishedTypes())
	t.assertPublishedTimes()

	errorEvent, ok := t.published[2].event.(*wf.ErrorEvent)
	t.Require().True(ok)
	t.ErrorIs(errorEvent.Err, recvErr)
}

func (t *WorkflowRunnerTestSuite) assertSkipped(wfName commonworkflow.WorkflowName, hasSteps bool) {
	t.NoError(t.runRecorded(wfName))

	t.Require().Equal([]string{"*wf.SkippedEvent"}, t.publishedTypes())
	t.assertPublishedTimes()

	skippedEvent, ok := t.published[0].event.(*wf.SkippedEvent)
	t.Require().True(ok)
	t.Equal(hasSteps, skippedEvent.HasSteps)
}

func (t *WorkflowRunnerTestSuite) TestRunWorkflow_SkippedServiceWorkflowWithSteps() {
	t.hasServiceWorkflowRun = true
	t.mockServiceWorkflow(
		commonworkflow.FirstPreExecuteService,
		compose_types.WorkflowStep{NameValue: "test", RunValue: "echo test"},
	)

	t.assertSkipped(commonworkflow.FirstPreExecuteService, true)
}

func (t *WorkflowRunnerTestSuite) TestRunWorkflow_SkippedContainerWorkflowWithSteps() {
	t.hasFirstContainerWorkflowRun = true
	t.mockServiceWorkflow(
		commonworkflow.FirstPreExecuteContainer,
		compose_types.WorkflowStep{NameValue: "test", RunValue: "echo test"},
	)

	t.assertSkipped(commonworkflow.FirstPreExecuteContainer, true)
}

func (t *WorkflowRunnerTestSuite) TestRunWorkflow_SkippedWithoutSteps() {
	t.hasServiceWorkflowRun = true
	t.mockServiceWorkflow(commonworkflow.FirstPreExecuteService)

	t.assertSkipped(commonworkflow.FirstPreExecuteService, false)
}
