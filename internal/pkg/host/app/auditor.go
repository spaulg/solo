package app

import (
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
)

type Auditor interface {
	events.Subscriber

	RecordExecutionEvent(orchestratorName string, callback func() error) error
}
