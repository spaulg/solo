package domain

import (
	"testing"

	"github.com/stretchr/testify/suite"

	commonworkflow "github.com/spaulg/solo/internal/pkg/common/domain/wms"
)

func TestWorkflowExecTraceTestSuite(t *testing.T) {
	suite.Run(t, new(WorkflowExecTraceTestSuite))
}

type WorkflowExecTraceTestSuite struct {
	suite.Suite
}

func (t *WorkflowExecTraceTestSuite) TestNewWorkflowExecTrace() {
	workflowExecTrace := NewWorkflowExecTrace()
	t.NotNil(workflowExecTrace)

	var loaded bool

	loaded = workflowExecTrace.MarkExecuted("service", commonworkflow.FirstPreExecuteService)
	t.Equal([]string{"service:first_pre_execute_service"}, workflowExecTrace.Get())
	t.True(loaded)

	loaded = workflowExecTrace.MarkExecuted("service", commonworkflow.PreExecuteService)
	t.Equal([]string{"service:first_pre_execute_service", "service:pre_execute_service"}, workflowExecTrace.Get())
	t.True(loaded)

	loaded = workflowExecTrace.MarkExecuted("service", commonworkflow.FirstPreExecuteService)
	t.Equal([]string{"service:first_pre_execute_service", "service:pre_execute_service"}, workflowExecTrace.Get())
	t.False(loaded)

	workflowExecTrace.Clear([]string{"service"}, []commonworkflow.WorkflowName{commonworkflow.FirstPreExecuteService})
	t.Equal([]string{"service:pre_execute_service"}, workflowExecTrace.Get())
}
