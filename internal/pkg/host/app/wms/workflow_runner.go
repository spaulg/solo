package wms

import (
	"fmt"
	"time"

	wf2 "github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	domain2 "github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
	"github.com/spaulg/solo/internal/pkg/host/infra/grpc/service_definitions/wfsession"
)

type WorkflowRunner struct {
	config          *domain2.Config
	project         domain2.Project
	eventManager    events.Manager
	workflowFactory wf2.Factory
	clock           func() time.Time
}

func NewWorkflowRunner(
	config *domain2.Config,
	project domain2.Project,
	eventManager events.Manager,
	workflowFactory wf2.Factory,
	clock func() time.Time,
) *WorkflowRunner {
	return &WorkflowRunner{
		config:          config,
		project:         project,
		eventManager:    eventManager,
		workflowFactory: workflowFactory,
		clock:           clock,
	}
}

func (t *WorkflowRunner) RunWorkflow(workflowSession wfsession.Session) error {
	// Handle previously run once-only workflows
	hasServiceWorkflowRun, err := workflowSession.HasServiceWorkflowRun(workflowSession.GetServiceName())
	if err != nil {
		return fmt.Errorf("failed to check if service workflow has run: %w", err)
	}

	hasFirstContainerWorkflowRun := workflowSession.HasFirstContainerWorkflowRun()

	if hasServiceWorkflowRun || hasFirstContainerWorkflowRun {
		t.eventManager.Publish(&wf2.SkippedEvent{
			BaseWorkflowEvent: t.newBaseEvent(workflowSession),
			Successful:        true,
			HasSteps:          t.hasSteps(workflowSession),
		})
	} else {
		workflowSuccess, err := t.handleRunWorkflow(workflowSession)

		if err != nil {
			return err
		}

		t.eventManager.Publish(&wf2.CompleteEvent{
			BaseWorkflowEvent: t.newBaseEvent(workflowSession),
			Successful:        workflowSuccess,
		})
	}

	return workflowSession.MarkCompletion()
}

func (t *WorkflowRunner) handleRunWorkflow(workflowSession wfsession.Session) (bool, error) {
	workflowSuccess := true

	t.eventManager.Publish(&wf2.StartedEvent{
		BaseWorkflowEvent: t.newBaseEvent(workflowSession),
	})

	serviceWorkingDirectory, err := workflowSession.GetWorkingDirectory()
	if err != nil {
		return false, err
	}

	workflow, err := t.workflowFactory.Make(
		t.config,
		t.project,
		workflowSession.GetServiceName(),
		serviceWorkingDirectory,
		workflowSession.GetWorkflowName(),
	)

	if err != nil {
		return false, fmt.Errorf("failed to create workflow: %w", err)
	}

	if workflow != nil {
		for step := range workflow.StepIterator() {
			err := step.Trigger(func() error {
				// Trigger callback
				t.eventManager.Publish(&wf2.StepStartedEvent{
					BaseWorkflowEvent: t.newBaseEvent(workflowSession),
					StepID:            step.GetID(),
					Name:              step.GetName(),
					Command:           step.GetCommand(),
					Arguments:         step.GetArguments(),
					Cwd:               step.GetWorkingDirectory(),
					Shell:             step.GetShell(),
				})

				return workflowSession.RunCommand(&wfsession.RunCommandRequest{
					Command:          step.GetCommand(),
					Arguments:        step.GetArguments(),
					WorkingDirectory: step.GetWorkingDirectory(),
				})
			}, func() (*uint8, error) {
				// Progress callback
				result, err := workflowSession.RecvCommandResponse()
				if err != nil {
					return nil, err
				}

				t.eventManager.Publish(&wf2.StepOutputEvent{
					BaseWorkflowEvent: t.newBaseEvent(workflowSession),
					StepID:            step.GetID(),
					Stdout:            result.Stdout,
					Stderr:            result.Stderr,
				})

				return result.ExitCode, nil
			}, func(exitCode uint8) error {
				// Completion callback
				t.eventManager.Publish(&wf2.StepCompleteEvent{
					BaseWorkflowEvent: t.newBaseEvent(workflowSession),
					StepID:            step.GetID(),
					ExitCode:          exitCode,
					Command:           step.GetCommand(),
					Arguments:         step.GetArguments(),
					Cwd:               step.GetWorkingDirectory(),
					Shell:             step.GetShell(),
				})

				if exitCode != 0 {
					workflowSuccess = false
				}

				return nil
			})

			if err != nil {
				t.eventManager.Publish(&wf2.ErrorEvent{
					BaseWorkflowEvent: t.newBaseEvent(workflowSession),
					Err:               err,
				})

				return false, err
			}

			// If the step failed, skip the remaining steps
			if !workflowSuccess {
				return workflowSuccess, nil
			}
		}
	}

	return workflowSuccess, nil
}

// hasSteps reports whether the service defines steps for the workflow.
func (t *WorkflowRunner) hasSteps(workflowSession wfsession.Session) bool {
	service := t.project.Services().GetService(workflowSession.GetServiceName())
	workflow := service.GetServiceWorkflow(workflowSession.GetWorkflowName().String())

	return len(workflow.Steps()) > 0
}

// newBaseEvent returns the fields common to all events, for an event happening now.
func (t *WorkflowRunner) newBaseEvent(workflowSession wfsession.Session) wf2.BaseWorkflowEvent {
	return wf2.BaseWorkflowEvent{
		OccurredAt:        t.clock(),
		ServiceName:       workflowSession.GetServiceName(),
		ContainerName:     workflowSession.GetContainerName(),
		FullContainerName: workflowSession.GetFullContainerName(),
		WorkflowName:      workflowSession.GetWorkflowName(),
	}
}
