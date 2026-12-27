package app

import (
	"fmt"
	"log/slog"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
	"github.com/spaulg/solo/internal/pkg/host/infra/container"
)

func startGuard(
	orchestrator container.Orchestrator,
	containerEntrypointPath string,
) func(container string, guardCallback func(name workflowcommon.WorkflowName) error) error {
	return func(container string, guardCallback func(name workflowcommon.WorkflowName) error) error {
		if err := guardCallback(workflowcommon.FirstPreExecuteContainer); err != nil {
			return err
		}

		if err := guardCallback(workflowcommon.FirstPreExecuteService); err != nil {
			return err
		}

		if err := guardCallback(workflowcommon.PreExecuteContainer); err != nil {
			return err
		}

		if err := guardCallback(workflowcommon.PreExecuteService); err != nil {
			return err
		}

		// Exec post execute commands
		postExecuteEvents := []workflowcommon.WorkflowName{
			workflowcommon.PostExecuteContainer,
			workflowcommon.PostExecuteService,
			workflowcommon.FirstPostExecuteContainer,
			workflowcommon.FirstPostExecuteService,
		}

		for _, event := range postExecuteEvents {
			postExecuteCommand := []string{
				containerEntrypointPath,
				"trigger-event",
				event.String(),
			}

			if err := orchestrator.StartCommand(container, postExecuteCommand); err != nil {
				return fmt.Errorf("error running compose: %w", err)
			}

			if err := guardCallback(event); err != nil {
				return err
			}
		}

		return nil
	}
}

func stopGuard(
	orchestrator container.Orchestrator,
	containerEntrypointPath string,
	soloCtx *context.CliContext,
) func(container string, guardCallback func(name workflowcommon.WorkflowName) error) error {
	return func(container string, guardCallback func(_ workflowcommon.WorkflowName) error) error {
		// Exec pre stop commands
		preStopCommand := []string{
			containerEntrypointPath,
			"trigger-event",
			workflowcommon.PreStopContainer.String(),
		}

		if err := orchestrator.StartCommand(container, preStopCommand); err != nil {
			return fmt.Errorf("error running compose: %w", err)
		}

		if err := guardCallback(workflowcommon.PreStopContainer); err != nil {
			soloCtx.Logger.Warn("Pre-stop workflow did not complete successfully, continuing",
				slog.String("container", container), slog.Any("error", err))
		}

		return nil
	}
}

func destroyGuard(
	orchestrator container.Orchestrator,
	containerEntrypointPath string,
	soloCtx *context.CliContext,
) func(container string, guardCallback func(name workflowcommon.WorkflowName) error) error {
	return func(container string, guardCallback func(_ workflowcommon.WorkflowName) error) error {
		// Exec pre destroy commands
		preDestroyCommand := []string{
			containerEntrypointPath,
			"trigger-event",
			workflowcommon.PreDestroyContainer.String(),
		}

		if err := orchestrator.StartCommand(container, preDestroyCommand); err != nil {
			return fmt.Errorf("error running compose: %w", err)
		}

		if err := guardCallback(workflowcommon.PreDestroyContainer); err != nil {
			soloCtx.Logger.Warn("Pre-destroy workflow did not complete successfully, continuing",
				slog.String("container", container), slog.Any("error", err))
		}

		return nil
	}
}
