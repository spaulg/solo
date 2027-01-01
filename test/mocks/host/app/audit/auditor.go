package audit

import (
	"github.com/stretchr/testify/mock"

	"github.com/spaulg/solo/internal/pkg/host/domain/events"
)

type MockAuditor struct {
	mock.Mock
}

func (m *MockAuditor) Publish(event events.Event) {
	m.Called(event)
}

func (m *MockAuditor) RecordExecutionEvent(orchestratorName string, callback func() error) error {
	_ = m.Called(orchestratorName, callback)
	return callback()
}
