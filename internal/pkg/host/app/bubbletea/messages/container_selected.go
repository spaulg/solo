package messages

import (
	"github.com/spaulg/solo/internal/pkg/host/domain"
)

// ContainerSelected reports the container selected for a recorded command. Container
// is nil if there are no containers to list for the command.
type ContainerSelected struct {
	ExecutionEventName string
	Container          *domain.ContainerTimeline
}
