package repository

import (
	"github.com/stretchr/testify/mock"

	"github.com/spaulg/solo/internal/pkg/host/domain"
)

type MockTimelineRepository struct {
	mock.Mock
}

func (m *MockTimelineRepository) Append(filePath string, entry domain.TimelineEntry) error {
	args := m.Called(filePath, entry)
	return args.Error(0)
}

func (m *MockTimelineRepository) Load(filePath string) ([]domain.TimelineEntry, error) {
	args := m.Called(filePath)
	if entries, ok := args.Get(0).([]domain.TimelineEntry); ok {
		return entries, args.Error(1)
	}

	return nil, args.Error(1)
}
