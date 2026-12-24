package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/app/project"
	"github.com/spaulg/solo/internal/pkg/host/app/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
	"github.com/spaulg/solo/internal/pkg/host/infra/container"
	"github.com/spaulg/solo/internal/pkg/host/infra/grpc"
)

const workflowExecTrackerFile = "workflow_exec_tracker.json"

type ProjectControl struct {
	soloCtx                     *context.CliContext
	eventManager                events.Manager
	orchestratorFactory         OrchestratorFactory
	grpcServerFactory           grpc.ServerFactory
	workflowGuardFactory        WorkflowGuardFactory
	auditor                     Auditor
	workflowExecTraceRepository domain.WorkflowExecTraceRepository
}

func NewProjectControl(
	soloCtx *context.CliContext,
	workflowManager events.Manager,
	orchestratorFactory OrchestratorFactory,
	grpcServerFactory grpc.ServerFactory,
	workflowGuardFactory WorkflowGuardFactory,
	auditor Auditor,
	workflowExecTraceRepository domain.WorkflowExecTraceRepository,
) *ProjectControl {
	return &ProjectControl{
		soloCtx:                     soloCtx,
		eventManager:                workflowManager,
		orchestratorFactory:         orchestratorFactory,
		grpcServerFactory:           grpcServerFactory,
		workflowGuardFactory:        workflowGuardFactory,
		auditor:                     auditor,
		workflowExecTraceRepository: workflowExecTraceRepository,
	}
}

func (t *ProjectControl) Start() error {
	return t.auditor.RecordExecutionEvent(func() error {
		return t.internalStart()
	})
}

func (t *ProjectControl) Stop() error {
	return t.auditor.RecordExecutionEvent(func() error {
		return t.internalStop()
	})
}

func (t *ProjectControl) Restart() error {
	return t.auditor.RecordExecutionEvent(func() error {
		res := t.internalStop()
		if res != nil {
			return res
		}

		return t.internalStart()
	})
}

func (t *ProjectControl) Rebuild() error {
	return t.auditor.RecordExecutionEvent(func() error {
		return t.internalRebuild()
	})
}

func (t *ProjectControl) Destroy() error {
	return t.auditor.RecordExecutionEvent(func() error {
		res := t.internalDestroy()
		if res != nil {
			return res
		}

		profiles := t.soloCtx.Project.Profiles()
		if len(profiles) == 1 && profiles[0] == "*" {
			res = t.internalClean(false)
		}

		return res
	})
}

// Clean destroys the containers, then deletes state once awaitCleanup returns.
// It is not called if destroying the containers fails.
func (t *ProjectControl) Clean(purgeStateDirectory bool, awaitCleanup func()) error {
	if err := t.internalDestroy(); err != nil {
		return err
	}

	awaitCleanup()

	return t.internalClean(purgeStateDirectory)
}

func (t *ProjectControl) internalStart() error {
	orchestrator, err := t.orchestratorFactory.Build()
	if err != nil {
		return fmt.Errorf("failed to build orchestrator: %w", err)
	}

	// Write compose file
	exists, err := t.composeFileExists()
	if err != nil {
		return fmt.Errorf("compose file does not exist: %w", err)
	}

	if !exists {
		t.soloCtx.Logger.Info("Generating compose file")
		composeYml, err := orchestrator.ExportComposeConfiguration(t.soloCtx.Config, t.soloCtx.Project)
		if err != nil {
			return fmt.Errorf("failed to export compose file: %w", err)
		}

		if err := t.exportComposeFile(composeYml); err != nil {
			return err
		}

		// Reload project using generated compose file
		reloadedProject, err := project.FindProject(t.soloCtx.Project.GetDirectory(), t.soloCtx.Config, t.soloCtx.Project.Profiles())
		if err != nil {
			return err
		}

		t.soloCtx.Project = reloadedProject
	}

	serviceStatus, err := orchestrator.ServicesStatus(t.soloCtx.Project.Services().ServiceNames())
	if err != nil {
		return fmt.Errorf("failed to check service status: %w", err)
	}

	if len(serviceStatus.NotRunningServices) == 0 {
		t.soloCtx.Logger.Info("All required services already running")
		return nil
	}

	workflowExecutionTracker, err := wms.NewWorkflowExecTracker(
		t.soloCtx.Project.ResolveStateDirectory(workflowExecTrackerFile),
		t.workflowExecTraceRepository,
	)

	if err != nil {
		return fmt.Errorf("failed to load workflow execution tracker: %w", err)
	}

	// Start GRPC services
	grpcServer, err := t.launchGrpcService(orchestrator, workflowExecutionTracker)
	if err != nil {
		return fmt.Errorf("failed to build GRPC server: %w", err)
	}

	defer grpcServer.Stop()

	if err := t.copyEntrypointToState(); err != nil {
		return fmt.Errorf("failed to copy entrypoint to state directory: %w", err)
	}

	// Populate a list of container names that will be started
	containerNames, err := t.soloCtx.Project.Services().ContainerNames(serviceStatus.NotRunningServices)
	if err != nil {
		return fmt.Errorf("failed to convert service names to container names: %w", err)
	}

	workflowNames := []workflowcommon.WorkflowName{
		workflowcommon.FirstPreStartContainer,
		workflowcommon.FirstPreStartService,
		workflowcommon.PreStartContainer,
		workflowcommon.PreStartService,
		workflowcommon.PostStartContainer,
		workflowcommon.PostStartService,
		workflowcommon.FirstPostStartContainer,
		workflowcommon.FirstPostStartService,
	}

	guard := t.workflowGuardFactory.Build(workflowNames, containerNames)
	t.eventManager.Subscribe(guard)
	defer t.eventManager.Unsubscribe(guard)

	t.publishContainersAwaited(containerNames)

	// Start compose services
	if err := orchestrator.ComposeUp(t.soloCtx.Project.Services().ServiceNames()); err != nil {
		return fmt.Errorf("failed to start services: %w", err)
	}

	if err := guard.Wait(startGuard(orchestrator, t.soloCtx.Config.Entrypoint.ContainerEntrypointPath)); err != nil {
		return fmt.Errorf("error waiting for services to complete workflows: %w", err)
	}

	// Wait for all events to be delivered
	t.soloCtx.Logger.Debug("Waiting for all remaining events to be delivered")
	t.eventManager.Wait()

	t.soloCtx.Logger.Debug("Finished starting all services successfully")
	return nil
}

func (t *ProjectControl) internalStop() error {
	if exists, err := t.composeFileExists(); !exists || err != nil {
		return err
	}

	// Build orchestrator
	orchestrator, err := t.orchestratorFactory.Build()
	if err != nil {
		return fmt.Errorf("failed to build orchestrator: %w", err)
	}

	// Build workflow service map
	serviceStatus, err := orchestrator.ServicesStatus(t.soloCtx.Project.Services().ServiceNames())
	if err != nil {
		return fmt.Errorf("failed to check service status: %w", err)
	}

	if len(serviceStatus.RunningServices) > 0 {
		workflowExecutionTracker, err := wms.NewWorkflowExecTracker(
			t.soloCtx.Project.ResolveStateDirectory(workflowExecTrackerFile),
			t.workflowExecTraceRepository,
		)

		if err != nil {
			return fmt.Errorf("failed to load workflow execution tracker: %w", err)
		}

		// Start GRPC services
		grpcServer, err := t.launchGrpcService(orchestrator, workflowExecutionTracker)
		if err != nil {
			return fmt.Errorf("failed to build GRPC server: %w", err)
		}

		defer grpcServer.Stop()

		// Populate a list of container names that will be stopped
		servicesToStop := serviceStatus.RunningServices
		containerNames, err := t.soloCtx.Project.Services().ContainerNames(servicesToStop)
		if err != nil {
			return fmt.Errorf("failed to convert service names to container names: %w", err)
		}

		workflowNames := []workflowcommon.WorkflowName{
			workflowcommon.PreStopContainer,
		}

		guard := t.workflowGuardFactory.Build(workflowNames, containerNames)
		t.eventManager.Subscribe(guard)
		defer t.eventManager.Unsubscribe(guard)

		t.publishContainersAwaited(containerNames)

		if err := guard.Wait(stopGuard(orchestrator, t.soloCtx.Config.Entrypoint.ContainerEntrypointPath, t.soloCtx)); err != nil {
			return fmt.Errorf("error waiting for services to complete workflows: %w", err)
		}
	}

	if err := orchestrator.ComposeStop(t.soloCtx.Project.Services().ExclusiveServiceNames()); err != nil {
		return fmt.Errorf("failed to stop services: %w", err)
	}

	// Wait for all events to be delivered
	t.eventManager.Wait()

	return nil
}

func (t *ProjectControl) internalDestroy() error {
	if exists, err := t.composeFileExists(); !exists || err != nil {
		return nil
	}

	// Build orchestrator
	orchestrator, err := t.orchestratorFactory.Build()
	if err != nil {
		return fmt.Errorf("failed to build orchestrator: %w", err)
	}

	// Build workflow service map
	serviceStatus, err := orchestrator.ServicesStatus(t.soloCtx.Project.Services().ServiceNames())
	if err != nil {
		return fmt.Errorf("failed to check service status: %w", err)
	}

	workflowExecutionTracker, err := wms.NewWorkflowExecTracker(
		t.soloCtx.Project.ResolveStateDirectory(workflowExecTrackerFile),
		t.workflowExecTraceRepository,
	)

	if err != nil {
		return fmt.Errorf("failed to load workflow execution tracker: %w", err)
	}

	if len(serviceStatus.RunningServices) > 0 {
		// Start GRPC services
		grpcServer, err := t.launchGrpcService(orchestrator, workflowExecutionTracker)
		if err != nil {
			return fmt.Errorf("failed to build GRPC server: %w", err)
		}

		defer grpcServer.Stop()

		// Populate a list of container names that will be destroyed
		servicesToDestroy := serviceStatus.RunningServices
		containerNames, err := t.soloCtx.Project.Services().ContainerNames(servicesToDestroy)
		if err != nil {
			return fmt.Errorf("failed to convert service names to container names: %w", err)
		}

		workflowNames := []workflowcommon.WorkflowName{
			workflowcommon.PreDestroyContainer,
		}

		guard := t.workflowGuardFactory.Build(workflowNames, containerNames)
		t.eventManager.Subscribe(guard)
		defer t.eventManager.Unsubscribe(guard)

		t.publishContainersAwaited(containerNames)

		if err := guard.Wait(destroyGuard(orchestrator, t.soloCtx.Config.Entrypoint.ContainerEntrypointPath, t.soloCtx)); err != nil {
			return fmt.Errorf("error waiting for services to complete workflows: %w", err)
		}
	}

	if err := orchestrator.ComposeDown(t.soloCtx.Project.Services().ExclusiveServiceNames()); err != nil {
		return fmt.Errorf("failed to destroy services: %w", err)
	}

	// Wait for all events to be delivered
	t.eventManager.Wait()

	// Reset service workflow status for affected services
	if err := workflowExecutionTracker.Clear(serviceStatus.RunningServices, workflowcommon.WorkflowNames); err != nil {
		return fmt.Errorf("failed to clear workflow execution tracker: %w", err)
	}

	return nil
}

func (t *ProjectControl) internalClean(purgeStateDirectory bool) error {
	var purgeDirectoryList []string

	if purgeStateDirectory {
		// Purge the entire state directory
		purgeDirectoryList = []string{t.soloCtx.Project.GetStateDirectoryRoot()}
	} else {
		// Purge only certain subfolders
		purgeDirectoryList = []string{
			t.soloCtx.Project.GetGeneratedComposeFilePath(),
			t.soloCtx.Project.GetAllServicesStateDirectory(),
			t.soloCtx.Project.GetServiceStateDirectoryRoot(),
		}
	}

	for _, purgeDirectory := range purgeDirectoryList {
		if err := os.RemoveAll(purgeDirectory); err != nil {
			return fmt.Errorf("failed to remove state directory %s: %w", purgeDirectory, err)
		}
	}

	return nil
}

func (t *ProjectControl) internalRebuild() error {
	// Build orchestrator
	orchestrator, err := t.orchestratorFactory.Build()
	if err != nil {
		return fmt.Errorf("failed to build orchestrator: %w", err)
	}

	// Build workflow service map
	serviceStatus, err := orchestrator.ServicesStatus(nil)
	if err != nil {
		return fmt.Errorf("failed to check service status: %w", err)
	}

	profiles, err := t.soloCtx.Project.Services().ProfilesOfServices(serviceStatus.RunningServices)
	if err != nil {
		return fmt.Errorf("failed to get profiles of services: %w", err)
	}

	if err := t.internalDestroy(); err != nil {
		return err
	}

	if err := t.internalClean(false); err != nil {
		return err
	}

	// Re-scan for the project file and reload to prevent compounding
	// config decoration on the same compose file when starting
	reloadedProject, err := project.FindProject(t.soloCtx.Project.GetDirectory(), t.soloCtx.Config, profiles)
	if err != nil {
		return err
	}

	t.soloCtx.Project = reloadedProject

	return t.internalStart()
}

func (t *ProjectControl) exportComposeFile(composeYml []byte) error {
	composeDirectory := path.Dir(t.soloCtx.Project.GetGeneratedComposeFilePath())
	if _, err := os.Stat(composeDirectory); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("failed to check .solo directory existence: %w", err)
		}

		if err := os.MkdirAll(composeDirectory, 0755); err != nil {
			return fmt.Errorf("failed to create .solo directory: %w", err)
		}
	}

	if err := os.WriteFile(t.soloCtx.Project.GetGeneratedComposeFilePath(), composeYml, 0600); err != nil {
		return fmt.Errorf("failed to write compose file: %w", err)
	}

	return nil
}

func (t *ProjectControl) composeFileExists() (bool, error) {
	if _, err := os.Stat(t.soloCtx.Project.GetGeneratedComposeFilePath()); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}

		return false, fmt.Errorf("error looking for compose file: %w", err)
	}

	return true, nil
}

func (t *ProjectControl) copyEntrypointToState() error {
	src := t.soloCtx.Config.Entrypoint.HostEntrypointPath
	dst := path.Join(t.soloCtx.Project.GetStateDirectoryRoot(), "solo-entrypoint")

	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}

	defer sourceFile.Close()

	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}

	defer destFile.Close()

	if _, err := io.Copy(destFile, sourceFile); err != nil {
		return err
	}

	if err := os.Chmod(dst, 0755); err != nil {
		return err
	}

	return nil
}

// publishContainersAwaited announces the containers that are about to be
// waited for. Nothing is published if there are none.
func (t *ProjectControl) publishContainersAwaited(containerNames []string) {
	if len(containerNames) == 0 {
		return
	}

	t.eventManager.Publish(&wf.ContainersAwaitedEvent{
		FullContainerNames: containerNames,
	})
}

func (t *ProjectControl) launchGrpcService(
	orchestrator container.Orchestrator,
	workflowExecutionTracker *wms.WorkflowExecTracker,
) (grpc.Server, error) {
	grpcServer, err := t.grpcServerFactory.Build(
		orchestrator,
		workflowExecutionTracker,
		t.soloCtx.Project,
		t.soloCtx.Config.Workflow.Grpc.ServerPort,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to build GRPC server: %w", err)
	}

	if err := grpcServer.Start(); err != nil {
		return nil, fmt.Errorf("failed to start GRPC server: %w", err)
	}

	return grpcServer, nil
}
