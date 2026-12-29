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
	t.mockWorkflowManager.On("Wait").Return().Maybe()

	t.mockOrchestrator = &container.MockOrchestrator{}
	t.mockOrchestrator.On("Name").Return("Docker").Maybe()
	t.mockProject = &compose.MockProject{}
	t.mockGrpcServer = &grpc.MockAsynchronousServer{}
	t.mockWorkflowGuardFactory = &wms.MockWorkflowGuardFactory{}
	t.mockWorkflowGuard = &wms.MockWorkflowGuard{}
	t.mockServices = &compose.MockServices{}
	t.mockServiceConfig = &compose.MockServiceConfig{}
	t.mockAuditor = &audit.MockAuditor{}

	t.mockAuditor.On("RecordExecutionEvent", mock.AnythingOfType("string"), mock.AnythingOfType("func() error"))

	t.mockLogHandler = &logging.MockHandler{}
	t.mockLogHandler.On("Enabled", mock.Anything, mock.Anything).Return(true)
	t.mockLogHandler.On("Handle", mock.Anything, mock.MatchedBy(func(record slog.Record) bool {
		return record.Message == "Waiting for all remaining events to be delivered"
	})).Return(nil).Maybe()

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

	t.mockOrchestrator.On("ComposeUp", serviceNames).Return(nil)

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
	t.mockWorkflowManager.AssertCalled(t.T(), "Wait")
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

	t.mockOrchestrator.On("ComposeStop", serviceNames).Return(nil)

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
	t.mockWorkflowManager.AssertCalled(t.T(), "Wait")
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

	t.mockOrchestrator.On("ComposeDown", serviceNames).Return(nil)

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
	t.mockWorkflowManager.AssertCalled(t.T(), "Wait")
	t.mockWorkflowGuard.AssertExpectations(t.T())
}

// sequenceAuditor notes when a recorded callback starts and returns.
type sequenceAuditor struct {
	audit.MockAuditor

	sequence         *[]string
	orchestratorName string
}

func (t *sequenceAuditor) RecordExecutionEvent(orchestratorName string, callback func() error) error {
	t.orchestratorName = orchestratorName
	*t.sequence = append(*t.sequence, "callback started")
	err := callback()
	*t.sequence = append(*t.sequence, "callback returned")

	return err
}

// newSequencedProjectControl returns a ProjectControl for a real project with one
// service, and the sequence in which its commands are recorded, the server is
// stopped and events are drained.
func (t *ProjectControlTestSuite) newSequencedProjectControl(
	servicesStatus *container_types.ServiceStatus,
) (*ProjectControl, *[]string) {
	composeYml := []byte("name: test\nservices:\n  test_server:\n    image: test\n")
	projectDirectory := t.T().TempDir()
	stateDirectory := filepath.Join(projectDirectory, ".solo")

	t.Require().NoError(os.Mkdir(stateDirectory, 0700))
	t.Require().NoError(os.WriteFile(filepath.Join(projectDirectory, "solo.yml"), composeYml, 0600))
	t.Require().NoError(os.WriteFile(filepath.Join(stateDirectory, "docker-compose.yml"), composeYml, 0600))

	t.soloCtx.Config.StateDirectoryName = ".solo"

	loadedProject, err := project.FindProject(projectDirectory, t.soloCtx.Config, []string{})
	t.Require().NoError(err)
	t.soloCtx.Project = loadedProject

	sequence := &[]string{}

	t.mockWorkflowManager = &events.MockEventManager{}
	t.mockWorkflowManager.On("Subscribe", mock.Anything)
	t.mockWorkflowManager.On("Unsubscribe", mock.Anything)
	t.mockWorkflowManager.On("Wait").Run(func(_ mock.Arguments) {
		*sequence = append(*sequence, "events drained")
	}).Return()

	t.mockGrpcServerFactory.On("Build", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(t.mockGrpcServer, nil)
	t.mockGrpcServer.On("Start").Return(nil)
	t.mockGrpcServer.On("Stop").Run(func(_ mock.Arguments) {
		*sequence = append(*sequence, "server stopped")
	}).Return()

	t.mockOrchestrator.On("ServicesStatus", mock.Anything).Return(servicesStatus, nil)
	t.mockOrchestrator.On("ExportComposeConfiguration", mock.Anything, mock.Anything).Return(composeYml, nil)
	t.mockOrchestrator.On("ComposeUp", mock.Anything).Return(nil)
	t.mockOrchestrator.On("ComposeStop", mock.Anything).Return(nil)
	t.mockOrchestrator.On("ComposeDown", mock.Anything).Return(nil)
	t.mockLogHandler.On("Handle", mock.Anything, mock.Anything).Return(nil)

	return NewProjectControl(
		t.soloCtx,
		t.mockWorkflowManager,
		t.mockOrchestratorFactory,
		t.mockGrpcServerFactory,
		t.mockWorkflowGuardFactory,
		&sequenceAuditor{sequence: sequence},
		t.mockWorkflowExecTraceRepository,
	), sequence
}

// assertDrainedLast checks that a command was recorded once, and that draining
// events was the last thing it did.
func (t *ProjectControlTestSuite) assertDrainedLast(sequence []string) {
	t.Require().GreaterOrEqual(len(sequence), 3, "%v", sequence)
	t.Equal("callback started", sequence[0])
	t.Equal([]string{"events drained", "callback returned"}, sequence[len(sequence)-2:])
	t.NotContains(sequence[1:len(sequence)-1], "callback started")
}

func (t *ProjectControlTestSuite) assertDrainedOnSuccess(command func(projectControl *ProjectControl) error) {
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	projectControl, sequence := t.newSequencedProjectControl(&container_types.ServiceStatus{})

	t.NoError(command(projectControl))
	t.assertDrainedLast(*sequence)
}

func (t *ProjectControlTestSuite) assertDrainedOnFailure(command func(projectControl *ProjectControl) error) {
	t.mockOrchestratorFactory.On("Build").Return(nil, errors.New("mock orchestrator build error"))
	projectControl, sequence := t.newSequencedProjectControl(&container_types.ServiceStatus{})

	t.ErrorContains(command(projectControl), "mock orchestrator build error")
	t.assertDrainedLast(*sequence)
}

func (t *ProjectControlTestSuite) TestStart_DrainsEventsOnSuccess() {
	t.assertDrainedOnSuccess((*ProjectControl).Start)
}

func (t *ProjectControlTestSuite) TestStart_DrainsEventsOnFailure() {
	t.assertDrainedOnFailure((*ProjectControl).Start)
}

func (t *ProjectControlTestSuite) TestStop_DrainsEventsOnSuccess() {
	t.assertDrainedOnSuccess((*ProjectControl).Stop)
}

func (t *ProjectControlTestSuite) TestStop_DrainsEventsOnFailure() {
	t.assertDrainedOnFailure((*ProjectControl).Stop)
}

func (t *ProjectControlTestSuite) TestRestart_DrainsEventsOnSuccess() {
	t.assertDrainedOnSuccess((*ProjectControl).Restart)
}

func (t *ProjectControlTestSuite) TestRestart_DrainsEventsOnFailure() {
	t.assertDrainedOnFailure((*ProjectControl).Restart)
}

func (t *ProjectControlTestSuite) TestRebuild_DrainsEventsOnSuccess() {
	t.assertDrainedOnSuccess((*ProjectControl).Rebuild)
}

func (t *ProjectControlTestSuite) TestRebuild_DrainsEventsOnFailure() {
	t.assertDrainedOnFailure((*ProjectControl).Rebuild)
}

func (t *ProjectControlTestSuite) TestDestroy_DrainsEventsOnSuccess() {
	t.assertDrainedOnSuccess((*ProjectControl).Destroy)
}

func (t *ProjectControlTestSuite) TestDestroy_DrainsEventsOnFailure() {
	t.assertDrainedOnFailure((*ProjectControl).Destroy)
}

func (t *ProjectControlTestSuite) TestStart_DrainsEventsAfterServerStops() {
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(errors.New("mock guard wait error"))

	projectControl, sequence := t.newSequencedProjectControl(&container_types.ServiceStatus{
		NotRunningServices: []string{"test_server"},
	})

	t.ErrorContains(projectControl.Start(), "mock guard wait error")
	t.Equal([]string{
		"callback started",
		"server stopped",
		"events drained",
		"callback returned",
	}, *sequence)
}

func (t *ProjectControlTestSuite) TestClean_DrainsEventsOnSuccess() {
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	t.mockWorkflowGuardFactory.On("Build", mock.Anything, mock.Anything).Return(t.mockWorkflowGuard)
	t.mockWorkflowGuard.On("Wait", mock.Anything).Return(nil)
	t.mockWorkflowExecTraceRepository.On("Load", mock.Anything).Return(nil, nil)
	t.mockWorkflowExecTraceRepository.On("Save", mock.Anything, mock.Anything).Return(nil)
	projectControl, sequence := t.newSequencedProjectControl(&container_types.ServiceStatus{
		RunningServices: []string{"test_server"},
	})

	t.NoError(projectControl.Clean(true))

	t.Contains(*sequence, "server stopped")
	t.assertDrainedWithoutRecording(*sequence)
}

func (t *ProjectControlTestSuite) TestClean_DrainsEventsOnFailure() {
	t.mockOrchestratorFactory.On("Build").Return(nil, errors.New("mock orchestrator build error"))
	projectControl, sequence := t.newSequencedProjectControl(&container_types.ServiceStatus{})

	t.ErrorContains(projectControl.Clean(true), "mock orchestrator build error")

	t.assertDrainedWithoutRecording(*sequence)
}

func (t *ProjectControlTestSuite) assertDrainedWithoutRecording(sequence []string) {
	t.Require().NotEmpty(sequence)
	t.Equal("events drained", sequence[len(sequence)-1])
	t.NotContains(sequence, "callback started")
}

func (t *ProjectControlTestSuite) TestStart_RecordsOrchestratorName() {
	t.mockOrchestratorFactory.On("Build").Return(t.mockOrchestrator, nil)
	projectControl, _ := t.newSequencedProjectControl(&container_types.ServiceStatus{})
	auditor := &sequenceAuditor{sequence: &[]string{}}
	projectControl.auditor = auditor

	t.NoError(projectControl.Start())
	t.Equal("Docker", auditor.orchestratorName)
}

func (t *ProjectControlTestSuite) TestOrchestratorName_IsEmptyWithoutOrchestrator() {
	t.mockOrchestratorFactory.On("Build").Return(nil, errors.New("mock orchestrator build error"))
	projectControl, _ := t.newSequencedProjectControl(&container_types.ServiceStatus{})

	t.Empty(projectControl.OrchestratorName())
}
