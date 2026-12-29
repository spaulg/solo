package progress

import (
	"time"

	progress2 "github.com/spaulg/solo/internal/pkg/common/domain/container/progress"
)

type ComposeProgressEvent struct {
	OccurredAt        time.Time
	ContextID         string
	Action            progress2.ComposeProgressAction
	EntityType        progress2.ProgressEntityTypeName
	FullEntityName    string
	ProjectEntityName string
	Status            progress2.ComposeProgressStatus
}

// OrchestratorFailedEvent reports that the orchestrator failed, with its own error message.
type OrchestratorFailedEvent struct {
	OccurredAt time.Time
	Message    string
}
