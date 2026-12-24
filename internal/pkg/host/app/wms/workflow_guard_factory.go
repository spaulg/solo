package wms

import (
	"log/slog"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	domain2 "github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
)

type WorkflowGuardFactory struct {
	logger       *slog.Logger
	config       *domain2.Config
	project      domain2.Project
	eventManager events.Manager
}

func NewWorkflowGuardFactory(
	logger *slog.Logger,
	config *domain2.Config,
	project domain2.Project,
	eventManager events.Manager,
) *WorkflowGuardFactory {
	return &WorkflowGuardFactory{
		logger:       logger,
		config:       config,
		project:      project,
		eventManager: eventManager,
	}
}

func (t *WorkflowGuardFactory) Build(workflowNames []workflowcommon.WorkflowName, containerNames []string) wf.Guard {
	return NewWorkflowGuard(t.logger, t.config, t.project, t.eventManager, workflowNames, containerNames)
}
