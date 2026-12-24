package app

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/app/project"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	domain2 "github.com/spaulg/solo/internal/pkg/host/domain"
	config2 "github.com/spaulg/solo/internal/pkg/host/domain/config"
	container_types "github.com/spaulg/solo/internal/pkg/host/infra/container"
	"github.com/spaulg/solo/test/mocks/host/app/audit"
	"github.com/spaulg/solo/test/mocks/host/infra/repository"

	"github.com/spaulg/solo/test"
	"github.com/spaulg/solo/test/mocks/host/app/events"
	"github.com/spaulg/solo/test/mocks/host/app/wms"
	"github.com/spaulg/solo/test/mocks/host/domain/compose"
	"github.com/spaulg/solo/test/mocks/host/infra/container"
	"github.com/spaulg/solo/test/mocks/host/infra/grpc"
	"github.com/spaulg/solo/test/mocks/logging"
)

func TestProjectControlTestSuite(t *testing.T) {
	suite.Run(t, new(ProjectControlTestSuite))
}

type ProjectControlTestSuite struct {
	suite.Suite

	soloCtx                         *context.CliContext
	mockProject                     *compose.MockProject
	mockOrchestratorFactory         *container.MockOrchestratorFactory
	mockGrpcServerFactory           *grpc.MockGRPCServerFactory
	mockWorkflowManager             *events.MockEventManager
	mockOrchestrator                *container.MockOrchestrator
	mockLogHandler                  *logging.MockHandler
	mockGrpcServer                  *grpc.MockAsynchronousServer
	mockWorkflowGuardFactory        *wms.MockWorkflowGuardFactory
	mockWorkflowGuard               *wms.MockWorkflowGuard
	mockServices                    *compose.MockServices
	mockServiceConfig               *compose.MockServiceConfig
	mockAuditor                     *audit.MockAuditor
	mockWorkflowExecTraceRepository *repository.MockJSONFileRepository[*domain2.WorkflowExecTrace]
}

func (t *ProjectControlTestSuite) SetupTest() {
	t.mockOrchestratorFactory = &container.MockOrchestratorFactory{}
	t.mockGrpcServerFactory = &grpc.MockGRPCServerFactory{}
	t.mockWorkflowManager = &events.MockEventManager{}
	t.mockOrchestrator = &container.MockOrchestrator{}
	t.mockProject = &compose.MockProject{}
	t.mockGrpcServer = &grpc.MockAsynchronousServer{}
	t.mockWorkflowGuardFactory = &wms.MockWorkflowGuardFactory{}
	t.mockWorkflowGuard = &wms.MockWorkflowGuard{}
	t.mockServices = &compose.MockServices{}
	t.mockServiceConfig = &compose.MockServiceConfig{}
	t.mockAuditor = &audit.MockAuditor{}

	t.mockAuditor.On("RecordExecutionEvent", mock.AnythingOfType("func() error"))

	t.mockLogHandler = &logging.MockHandler{}
	t.mockLogHandler.On("Enabled", mock.Anything, mock.Anything).Return(true)

	t.soloCtx = &context.CliContext{
		Project: t.mockProject,
		Logger:  slog.New(t.mockLogHandler),
		Config: &domain2.Config{
			Entrypoint: config2.EntrypointConfig{
				HostEntrypointPath: test.GetTestDataFilePath("entrypoint.sh"),
			},
			Workflow: config2.WorkflowConfig{
				Grpc: config2.GrpcConfig{
					ServerPort: 0,
				},
			},
		},
	}

	t.mockWorkflowExecTraceRepository = &repository.MockJSONFileRepository[*domain2.WorkflowExecTrace]{}
	workflowExecTrace := domain2.NewWorkflowExecTrace()

	t.mockWorkflowExecTraceRepository.On(
		"Load",
		mock.AnythingOfType("string"),
	).Return(workflowExecTrace, nil)

	t.mockWorkflowExecTraceRepository.On(
		"Save",
		mock.AnythingOfType("string"),
		mock.AnythingOfType("*domain.WorkflowExecTrace"),
	).Return(nil)
}

func (t *ProjectControlTestSuite) TestStart_OrchestratorFactoryReturnsError() {
	t.mockOrchestratorFactory.On("Build").Return(nil, errors.New("mock orchestrator build error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Start()

	t.ErrorContains(err, "failed to build orchestrator")
	t.ErrorContains(err, "mock orchestrator build error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_ServiceStatusReturnsError() {
	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(t.T().TempDir())
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(nil, errors.New("mock services status error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Start()

	t.ErrorContains(err, "failed to check service status")
	t.ErrorContains(err, "mock services status error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_AllServicesAlreadyRunning() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    make([]string, 0),
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     make([]string, 0),
		NotRunningServices: make([]string, 0),
	}

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(t.T().TempDir())
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)

	t.mockLogHandler.On("Handle", mock.Anything, mock.MatchedBy(func(record slog.Record) bool {
		return record.Message == "All required services already running"
	})).Return(nil)

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Start()

	t.Nil(err)

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockLogHandler.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_GRPCServerFailsToBuild() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    make([]string, 0),
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     []string{"test_server"},
		NotRunningServices: []string{"test_server"},
	}

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(t.T().TempDir())
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)

	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(nil, errors.New("mock grpc server build error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Start()

	t.ErrorContains(err, "failed to build GRPC server")
	t.ErrorContains(err, "mock grpc server build error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_GRPCServerFailsToStart() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    make([]string, 0),
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     []string{"test_server"},
		NotRunningServices: []string{"test_server"},
	}

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(t.T().TempDir())
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(errors.New("mock grpc server start error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Start()

	t.ErrorContains(err, "failed to start GRPC server")
	t.ErrorContains(err, "mock grpc server start error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_EntrypointCopyFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    make([]string, 0),
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     []string{"test_server"},
		NotRunningServices: []string{"test_server"},
	}

	t.mockProject.On("Services").Return(t.mockServices)

	serviceNames := []string{"test_server"}
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(t.T().TempDir())
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)

	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	t.mockProject.On("GetStateDirectoryRoot").Return(t.T().TempDir())

	t.soloCtx.Config.Entrypoint.HostEntrypointPath = test.GetTestDataFilePath("non_existent_entrypoint.sh")

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Start()

	t.ErrorContains(err, "failed to copy entrypoint to state directory")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_ContainerNamesFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    make([]string, 0),
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     []string{"test_server"},
		NotRunningServices: []string{"test_server"},
	}

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)

	serviceNames := []string{"test_server"}
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("Services").Return(t.mockServices)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(t.T().TempDir())
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockProject.On("GetStateDirectoryRoot").Return(t.T().TempDir())
	t.mockServices.On("ContainerNames", servicesStatus.NotRunningServices).Return(nil, errors.New("mock container names error"))

	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)

	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	t.soloCtx.Config.Entrypoint.HostEntrypointPath = test.GetTestDataFilePath("entrypoint.sh")

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Start()

	t.ErrorContains(err, "failed to convert service names to container names")
	t.ErrorContains(err, "mock container names error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_ComposeUpFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    make([]string, 0),
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     []string{"test_server"},
		NotRunningServices: []string{"test_server"},
	}

	serviceNames := []string{"test_server"}

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)

	t.mockProject.On("Services").Return(t.mockServices)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(t.T().TempDir())
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockProject.On("GetStateDirectoryRoot").Return(t.T().TempDir())
	t.mockServices.On("ContainerNames", servicesStatus.NotRunningServices).Return([]string{"test_server"}, nil)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)

	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	t.soloCtx.Config.Entrypoint.HostEntrypointPath = test.GetTestDataFilePath("entrypoint.sh")

	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)

	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Publish", &wf.ContainersAwaitedEvent{FullContainerNames: []string{"test_server"}}).Once()

	t.mockOrchestrator.On("ComposeUp", serviceNames).Return(errors.New("mock orchestrator error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Start()

	t.ErrorContains(err, "failed to start services")
	t.ErrorContains(err, "mock orchestrator error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
	t.mockWorkflowGuardFactory.AssertExpectations(t.T())
	t.mockWorkflowManager.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_GuardWaitFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    make([]string, 0),
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     []string{"test_server"},
		NotRunningServices: []string{"test_server"},
	}

	serviceNames := []string{"test_server"}

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)

	t.mockProject.On("Services").Return(t.mockServices)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(t.T().TempDir())
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockProject.On("GetStateDirectoryRoot").Return(t.T().TempDir())
	t.mockServices.On("ContainerNames", servicesStatus.NotRunningServices).Return([]string{"test_server"}, nil)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)

	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	t.soloCtx.Config.Entrypoint.HostEntrypointPath = test.GetTestDataFilePath("entrypoint.sh")

	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(errors.New("mock guard wait error"))

	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Publish", &wf.ContainersAwaitedEvent{FullContainerNames: []string{"test_server"}}).Once()

	t.mockOrchestrator.On("ComposeUp", serviceNames).Return(nil)

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Start()

	t.ErrorContains(err, "error waiting for services to complete workflows")
	t.ErrorContains(err, "mock guard wait error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
	t.mockWorkflowGuardFactory.AssertExpectations(t.T())
	t.mockWorkflowManager.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_Succeeds() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    make([]string, 0),
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     []string{"test_server"},
		NotRunningServices: []string{"test_server"},
	}

	serviceNames := []string{"test_server"}

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)

	t.mockProject.On("Services").Return(t.mockServices)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(t.T().TempDir())
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockProject.On("GetStateDirectoryRoot").Return(t.T().TempDir())
	t.mockServices.On("ContainerNames", servicesStatus.NotRunningServices).Return([]string{"test_server"}, nil)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)

	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	t.soloCtx.Config.Entrypoint.HostEntrypointPath = test.GetTestDataFilePath("entrypoint.sh")

	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(nil)

	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Publish", &wf.ContainersAwaitedEvent{FullContainerNames: []string{"test_server"}}).Once()

	t.mockOrchestrator.On("ComposeUp", serviceNames).Return(nil)

	t.mockWorkflowManager.On("Wait").Return(nil)

	t.mockLogHandler.On("Handle", mock.Anything, mock.MatchedBy(func(record slog.Record) bool {
		return record.Message == "Waiting for all remaining events to be delivered"
	})).Return(nil)

	t.mockLogHandler.On("Handle", mock.Anything, mock.MatchedBy(func(record slog.Record) bool {
		return record.Message == "Finished starting all services successfully"
	})).Return(nil)

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Start()

	t.Nil(err)

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
	t.mockWorkflowGuardFactory.AssertExpectations(t.T())
	t.mockWorkflowManager.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStop_OrchestratorFactoryFails() {
	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockOrchestratorFactory.On("Build").Return(nil, errors.New("mock orchestrator build error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Stop()

	t.ErrorContains(err, "failed to build orchestrator")
	t.ErrorContains(err, "mock orchestrator build error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStop_ServicesStatusFails() {
	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(nil, errors.New("mock services status error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Stop()

	t.ErrorContains(err, "failed to check service status")
	t.ErrorContains(err, "mock services status error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStop_GrpcServerBuildFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     make([]string, 0),
		NotRunningServices: make([]string, 0),
	}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)

	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(nil, errors.New("mock grpc server build error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Stop()

	t.ErrorContains(err, "failed to build GRPC server")
	t.ErrorContains(err, "mock grpc server build error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStop_GrpcServerStartFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     make([]string, 0),
		NotRunningServices: make([]string, 0),
	}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(errors.New("mock grpc server start error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Stop()

	t.ErrorContains(err, "failed to start GRPC server")
	t.ErrorContains(err, "mock grpc server start error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStop_ContainerNamesFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     make([]string, 0),
		NotRunningServices: make([]string, 0),
	}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("Services").Return(t.mockServices)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockServices.On("ContainerNames", []string{"test_server"}).Return(nil, errors.New("mock container names error"))

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Stop()

	t.ErrorContains(err, "failed to convert service names to container names")
	t.ErrorContains(err, "mock container names error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStop_GuardWaitFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     make([]string, 0),
		NotRunningServices: make([]string, 0),
	}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	t.mockProject.On("Services").Return(t.mockServices)

	serviceNames := []string{"test_server"}
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockServices.On("ContainerNames", []string{"test_server"}).Return([]string{"test_server"}, nil)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(errors.New("mock guard wait error"))
	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Publish", &wf.ContainersAwaitedEvent{FullContainerNames: []string{"test_server"}}).Once()

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Stop()

	t.ErrorContains(err, "error waiting for services to complete workflows")
	t.ErrorContains(err, "mock guard wait error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
	t.mockWorkflowGuardFactory.AssertExpectations(t.T())
	t.mockWorkflowManager.AssertExpectations(t.T())
	t.mockWorkflowGuard.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStop_ComposeStopFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     make([]string, 0),
		NotRunningServices: make([]string, 0),
	}

	serviceNames := []string{"test_server"}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	t.mockProject.On("Services").Return(t.mockServices)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockServices.On("ContainerNames", []string{"test_server"}).Return([]string{"test_server"}, nil)
	t.mockServices.On("ExclusiveServiceNames").Return(serviceNames)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(nil)
	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Publish", &wf.ContainersAwaitedEvent{FullContainerNames: []string{"test_server"}}).Once()
	t.mockOrchestrator.On("ComposeStop", serviceNames).Return(errors.New("mock compose stop error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Stop()

	t.ErrorContains(err, "failed to stop services")
	t.ErrorContains(err, "mock compose stop error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
	t.mockWorkflowGuardFactory.AssertExpectations(t.T())
	t.mockWorkflowManager.AssertExpectations(t.T())
	t.mockWorkflowGuard.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStop_Succeeds() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    make([]string, 0),
		ExitedServices:     make([]string, 0),
		AbsentServices:     make([]string, 0),
		NotRunningServices: make([]string, 0),
	}

	serviceNames := []string{"test_server"}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	t.mockProject.On("Services").Return(t.mockServices)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockServices.On("ExclusiveServiceNames").Return(serviceNames)
	t.mockServices.On("ContainerNames", []string{"test_server"}).Return([]string{"test_server"}, nil)

	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(nil)
	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Publish", &wf.ContainersAwaitedEvent{FullContainerNames: []string{"test_server"}}).Once()

	t.mockOrchestrator.On("ComposeStop", serviceNames).Return(nil)
	t.mockWorkflowManager.On("Wait").Return(nil)

	t.mockLogHandler.On("Handle", mock.Anything, mock.MatchedBy(func(record slog.Record) bool {
		return record.Message == "Finished stopping all services successfully"
	})).Return(nil)

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Stop()

	t.Nil(err)

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
	t.mockWorkflowGuardFactory.AssertExpectations(t.T())
	t.mockWorkflowManager.AssertExpectations(t.T())
	t.mockWorkflowGuard.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestDestroy_OrchestratorFactoryFails() {
	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockOrchestratorFactory.On("Build").Return(nil, errors.New("mock orchestrator build error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Destroy()
	t.ErrorContains(err, "failed to build orchestrator")
	t.ErrorContains(err, "mock orchestrator build error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestDestroy_ServicesStatusFails() {
	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(nil, errors.New("mock services status error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Destroy()
	t.ErrorContains(err, "failed to check service status")
	t.ErrorContains(err, "mock services status error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestDestroy_GrpcServerBuildFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    []string{},
		ExitedServices:     []string{},
		AbsentServices:     []string{},
		NotRunningServices: []string{},
	}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(nil, errors.New("mock grpc server build error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Destroy()
	t.ErrorContains(err, "failed to build GRPC server")
	t.ErrorContains(err, "mock grpc server build error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestDestroy_GrpcServerStartFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    []string{},
		ExitedServices:     []string{},
		AbsentServices:     []string{},
		NotRunningServices: []string{},
	}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(errors.New("mock grpc server start error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Destroy()
	t.ErrorContains(err, "failed to start GRPC server")
	t.ErrorContains(err, "mock grpc server start error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestDestroy_ContainerNamesFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    []string{},
		ExitedServices:     []string{},
		AbsentServices:     []string{},
		NotRunningServices: []string{},
	}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockServices.On("ContainerNames", []string{"test_server"}).Return(nil, errors.New("mock container names error"))
	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Destroy()
	t.ErrorContains(err, "failed to convert service names to container names")
	t.ErrorContains(err, "mock container names error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestDestroy_GuardWaitFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    []string{},
		ExitedServices:     []string{},
		AbsentServices:     []string{},
		NotRunningServices: []string{},
	}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("Services").Return(t.mockServices)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockServices.On("ContainerNames", []string{"test_server"}).Return([]string{"test_server"}, nil)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)
	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(errors.New("mock guard wait error"))
	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Publish", &wf.ContainersAwaitedEvent{FullContainerNames: []string{"test_server"}}).Once()

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Destroy()
	t.ErrorContains(err, "error waiting for services to complete workflows")
	t.ErrorContains(err, "mock guard wait error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
	t.mockWorkflowGuardFactory.AssertExpectations(t.T())
	t.mockWorkflowManager.AssertExpectations(t.T())
	t.mockWorkflowGuard.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestDestroy_ComposeDownFails() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    []string{},
		ExitedServices:     []string{},
		AbsentServices:     []string{},
		NotRunningServices: []string{},
	}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockServices.On("ExclusiveServiceNames").Return(serviceNames)
	t.mockServices.On("ContainerNames", []string{"test_server"}).Return([]string{"test_server"}, nil)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)

	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)

	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(nil)
	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Publish", &wf.ContainersAwaitedEvent{FullContainerNames: []string{"test_server"}}).Once()

	t.mockOrchestrator.On("ComposeDown", serviceNames).Return(errors.New("mock compose down error"))

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Destroy()
	t.ErrorContains(err, "failed to destroy services")
	t.ErrorContains(err, "mock compose down error")

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
	t.mockWorkflowGuardFactory.AssertExpectations(t.T())
	t.mockWorkflowManager.AssertExpectations(t.T())
	t.mockWorkflowGuard.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestDestroy_Succeeds() {
	servicesStatus := &container_types.ServiceStatus{
		RunningServices:    []string{"test_server"},
		StoppedServices:    []string{},
		ExitedServices:     []string{},
		AbsentServices:     []string{},
		NotRunningServices: []string{},
	}

	tmpDir := t.T().TempDir()
	composePath := tmpDir + "/docker-compose.yml"
	allServicesState := tmpDir + "/all_services"
	serviceStateDirRoot := tmpDir + "/services/foo"

	if err := os.WriteFile(composePath, []byte("version: '3'"), 0600); err != nil {
		t.Fail("Failed to copy compose file for test")
	}

	serviceNames := []string{"test_server"}
	t.mockServices.On("ServiceNames").Return(serviceNames)

	t.mockProject.On("Services").Return(t.mockServices)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("ResolveStateDirectory", "workflow_exec_tracker.json").Return(t.T().TempDir() + "/workflow_exec_tracker.json")
	t.mockProject.On("Profiles").Return([]string{"*"})
	t.mockProject.On("GetAllServicesStateDirectory").Return(allServicesState)
	t.mockProject.On("GetServiceStateDirectoryRoot").Return(serviceStateDirRoot)
	t.mockServices.On("ContainerNames", []string{"test_server"}).Return([]string{"test_server"}, nil)
	t.mockServices.On("ExclusiveServiceNames").Return(serviceNames)

	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockOrchestrator.On("ServicesStatus", serviceNames).Return(servicesStatus, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.AnythingOfType("*wms.WorkflowExecTracker"), t.mockProject, 0).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)

	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(nil)
	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Publish", &wf.ContainersAwaitedEvent{FullContainerNames: []string{"test_server"}}).Once()

	t.mockOrchestrator.On("ComposeDown", serviceNames).Return(nil)
	t.mockWorkflowManager.On("Wait").Return(nil)

	t.mockLogHandler.On("Handle", mock.Anything, mock.MatchedBy(func(record slog.Record) bool {
		return record.Message == "Finished destroying all services successfully"
	})).Return(nil)

	projectControl := NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)

	err := projectControl.Destroy()
	t.Nil(err)

	t.mockOrchestratorFactory.AssertExpectations(t.T())
	t.mockProject.AssertExpectations(t.T())
	t.mockOrchestrator.AssertExpectations(t.T())
	t.mockGrpcServerFactory.AssertExpectations(t.T())
	t.mockGrpcServer.AssertExpectations(t.T())
	t.mockWorkflowGuardFactory.AssertExpectations(t.T())
	t.mockWorkflowManager.AssertExpectations(t.T())
	t.mockWorkflowGuard.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_PublishesContainersAwaitedBeforeComposeUp() {
	t.mockLogHandler.On("Handle", mock.Anything, mock.Anything).Return(nil)
	t.expectRunningProject([]string{"test_server_1", "test_server_2"})
	t.mockOrchestrator.On("ServicesStatus", []string{"test_server"}).Return(notRunningStatus(), nil)

	published := t.recordContainersAwaited()
	t.mockOrchestrator.On("ComposeUp", []string{"test_server"}).Run(func(_ mock.Arguments) {
		t.Equal([][]string{{"test_server_1", "test_server_2"}}, *published)
	}).Return(nil)

	t.NoError(t.newProjectControl().Start())

	t.Len(*published, 1)
	t.mockOrchestrator.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestStart_DoesNotPublishContainersAwaitedWithoutContainers() {
	t.mockLogHandler.On("Handle", mock.Anything, mock.Anything).Return(nil)
	t.expectRunningProject([]string{})
	t.mockOrchestrator.On("ServicesStatus", []string{"test_server"}).Return(notRunningStatus(), nil)
	t.mockOrchestrator.On("ComposeUp", []string{"test_server"}).Return(nil)

	published := t.recordContainersAwaited()

	t.NoError(t.newProjectControl().Start())

	t.Empty(*published)
}

func (t *ProjectControlTestSuite) TestStop_DoesNotPublishContainersAwaitedWhenNothingRunning() {
	t.expectRunningProject([]string{"test_server"})
	t.mockOrchestrator.On("ServicesStatus", []string{"test_server"}).Return(notRunningStatus(), nil)
	t.mockOrchestrator.On("ComposeStop", []string{"test_server"}).Return(nil)

	published := t.recordContainersAwaited()

	t.NoError(t.newProjectControl().Stop())

	t.Empty(*published)
}

func (t *ProjectControlTestSuite) TestDestroy_DoesNotPublishContainersAwaitedWhenNothingRunning() {
	t.expectRunningProject([]string{"test_server"})
	t.mockProject.On("Profiles").Return([]string{})
	t.mockOrchestrator.On("ServicesStatus", []string{"test_server"}).Return(notRunningStatus(), nil)
	t.mockOrchestrator.On("ComposeDown", []string{"test_server"}).Return(nil)

	published := t.recordContainersAwaited()

	t.NoError(t.newProjectControl().Destroy())

	t.Empty(*published)
}

func (t *ProjectControlTestSuite) TestRestart_PublishesContainersAwaitedForStopAndStart() {
	t.mockLogHandler.On("Handle", mock.Anything, mock.Anything).Return(nil)
	t.expectRunningProject([]string{"test_server"})
	t.mockOrchestrator.On("ServicesStatus", []string{"test_server"}).Return(runningStatus(), nil).Once()
	t.mockOrchestrator.On("ServicesStatus", []string{"test_server"}).Return(notRunningStatus(), nil).Once()

	published := t.recordContainersAwaited()
	t.mockOrchestrator.On("ComposeStop", []string{"test_server"}).Run(func(_ mock.Arguments) {
		t.Len(*published, 1)
	}).Return(nil)
	t.mockOrchestrator.On("ComposeUp", []string{"test_server"}).Run(func(_ mock.Arguments) {
		t.Len(*published, 2)
	}).Return(nil)

	t.NoError(t.newProjectControl().Restart())

	t.Equal([][]string{{"test_server"}, {"test_server"}}, *published)
	t.mockOrchestrator.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestRebuild_PublishesContainersAwaitedForDestroyAndStart() {
	t.mockLogHandler.On("Handle", mock.Anything, mock.Anything).Return(nil)
	t.expectGuardedWorkflows()

	// Rebuild reloads the project from disk, so use a real one
	composeYml := []byte("name: test\nservices:\n  test_server:\n    image: scratch\n")
	projectDirectory := t.T().TempDir()
	t.NoError(os.WriteFile(filepath.Join(projectDirectory, project.DefaultProjectFileName), composeYml, 0600))

	t.soloCtx.Config.StateDirectoryName = domain2.DefaultStateDirectoryName
	loadedProject, err := project.FindProject(projectDirectory, t.soloCtx.Config, []string{})
	t.Require().NoError(err)
	t.Require().NoError(os.MkdirAll(loadedProject.GetStateDirectoryRoot(), 0700))
	t.Require().NoError(os.WriteFile(loadedProject.GetGeneratedComposeFilePath(), composeYml, 0600))
	t.soloCtx.Project = loadedProject

	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.Anything, mock.Anything, 0).Return(t.mockGrpcServer, nil)
	t.mockOrchestrator.On("ServicesStatus", []string(nil)).Return(runningStatus(), nil).Once()
	t.mockOrchestrator.On("ServicesStatus", []string{"test_server"}).Return(runningStatus(), nil).Once()
	t.mockOrchestrator.On("ServicesStatus", []string{"test_server"}).Return(notRunningStatus(), nil).Once()
	t.mockOrchestrator.On("ExportComposeConfiguration", mock.Anything, mock.Anything).Return(composeYml, nil)

	published := t.recordContainersAwaited()
	t.mockOrchestrator.On("ComposeDown", mock.Anything).Run(func(_ mock.Arguments) {
		t.Len(*published, 1)
	}).Return(nil)
	t.mockOrchestrator.On("ComposeUp", []string{"test_server"}).Run(func(_ mock.Arguments) {
		t.Len(*published, 2)
	}).Return(nil)

	t.NoError(t.newProjectControl().Rebuild())

	t.Equal([][]string{{"test-test_server-1"}, {"test-test_server-1"}}, *published)
	t.mockOrchestrator.AssertExpectations(t.T())
}

func (t *ProjectControlTestSuite) TestClean_DeletesStateOnlyAfterCleanupIsPermitted() {
	t.expectRunningProject([]string{"test_server"})
	t.recordContainersAwaited()
	t.mockOrchestrator.On("ServicesStatus", []string{"test_server"}).Return(runningStatus(), nil)
	t.mockOrchestrator.On("ComposeDown", []string{"test_server"}).Return(nil)

	stateDirectory := t.mockProject.GetStateDirectoryRoot()
	calls := 0

	t.NoError(t.newProjectControl().Clean(true, func() {
		calls++

		t.DirExists(stateDirectory)
		t.mockOrchestrator.AssertCalled(t.T(), "ComposeDown", []string{"test_server"})
	}))

	t.Equal(1, calls)
	t.NoDirExists(stateDirectory)
}

func (t *ProjectControlTestSuite) TestClean_DestroyFailsWithoutCleanup() {
	t.expectRunningProject([]string{"test_server"})
	t.recordContainersAwaited()
	t.mockOrchestrator.On("ServicesStatus", []string{"test_server"}).Return(runningStatus(), nil)
	t.mockOrchestrator.On("ComposeDown", []string{"test_server"}).Return(errors.New("mock compose down error"))

	err := t.newProjectControl().Clean(true, func() {
		t.Fail("cleanup must not be offered when destroying fails")
	})

	t.ErrorContains(err, "mock compose down error")
	t.DirExists(t.mockProject.GetStateDirectoryRoot())
}

func (t *ProjectControlTestSuite) newProjectControl() *ProjectControl {
	return NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		t.mockAuditor,
		t.mockWorkflowExecTraceRepository,
	)
}

// expectGuardedWorkflows sets up a guard and gRPC server that succeed.
func (t *ProjectControlTestSuite) expectGuardedWorkflows() {
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Return(nil)
	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(nil)
	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Wait")
}

// expectRunningProject sets up a project with one service, whose compose
// file has already been generated, with the given container names.
func (t *ProjectControlTestSuite) expectRunningProject(containerNames []string) {
	t.expectGuardedWorkflows()

	stateDirectory := t.T().TempDir()
	composePath := filepath.Join(stateDirectory, "docker-compose.yml")
	t.Require().NoError(os.WriteFile(composePath, []byte("services: {}"), 0600))

	serviceNames := []string{"test_server"}
	t.mockProject.On("Services").Return(t.mockServices)
	t.mockProject.On("GetGeneratedComposeFilePath").Return(composePath)
	t.mockProject.On("GetStateDirectoryRoot").Return(stateDirectory)
	t.mockProject.On("ResolveStateDirectory", workflowExecTrackerFile).
		Return(filepath.Join(stateDirectory, workflowExecTrackerFile))
	t.mockServices.On("ServiceNames").Return(serviceNames)
	t.mockServices.On("ExclusiveServiceNames").Return(serviceNames)
	t.mockServices.On("ContainerNames", serviceNames).Return(containerNames, nil)
	t.mockGrpcServerFactory.On("Build", t.mockOrchestrator, mock.Anything, t.mockProject, 0).Return(t.mockGrpcServer, nil)
}

// recordContainersAwaited collects the container names of each
// ContainersAwaitedEvent, in the order they are published.
func (t *ProjectControlTestSuite) recordContainersAwaited() *[][]string {
	published := make([][]string, 0)

	t.mockWorkflowManager.On("Publish", mock.AnythingOfType("*wf.ContainersAwaitedEvent")).
		Run(func(args mock.Arguments) {
			if event, ok := args.Get(0).(*wf.ContainersAwaitedEvent); ok {
				published = append(published, event.FullContainerNames)
			}
		})

	return &published
}

func runningStatus() *container_types.ServiceStatus {
	return &container_types.ServiceStatus{RunningServices: []string{"test_server"}}
}

func notRunningStatus() *container_types.ServiceStatus {
	return &container_types.ServiceStatus{NotRunningServices: []string{"test_server"}}
}
