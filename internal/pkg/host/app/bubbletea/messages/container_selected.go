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

// ContainerDeselected reports that the selection moved to the root entry of the
// container list, which is not a container.
type ContainerDeselected struct{}
