package context

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/spaulg/solo/test/mocks/host/domain/compose"
)

func TestCliContextTestSuite(t *testing.T) {
	suite.Run(t, new(CliContextTestSuite))
}

type CliContextTestSuite struct {
	suite.Suite

	mockProject *compose.MockProject
}

func (t *CliContextTestSuite) SetupTest() {
	t.mockProject = &compose.MockProject{}
	t.mockProject.On("ResolveStateDirectory", lockFileName).
		Return(filepath.Join(t.T().TempDir(), lockFileName))
}

func (t *CliContextTestSuite) TestUnlock_AllowsAnotherLock() {
	first := &CliContext{Project: t.mockProject}
	second := &CliContext{Project: t.mockProject}

	t.NoError(first.TryLock())
	t.ErrorContains(second.TryLock(), "could not acquire lock")

	t.NoError(first.Unlock())
	t.NoError(second.TryLock())
	t.NoError(second.Unlock())
}

func (t *CliContextTestSuite) TestUnlock_WithoutLock() {
	soloCtx := &CliContext{Project: t.mockProject}

	t.NoError(soloCtx.Unlock())
}

func (t *CliContextTestSuite) TestExecutionName() {
	soloCtx := &CliContext{
		TriggerDateTime: time.Date(2026, time.November, 16, 19, 48, 40, 655095032, time.UTC),
	}

	t.Equal("2026-11-16T19-48-40.655095032Z", soloCtx.ExecutionName())
}
