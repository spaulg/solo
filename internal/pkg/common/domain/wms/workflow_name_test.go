package wms

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

func TestWorkflowNameTestSuite(t *testing.T) {
	suite.Run(t, new(WorkflowNameTestSuite))
}

type WorkflowNameTestSuite struct {
	suite.Suite
}

func (t *WorkflowNameTestSuite) TestWorkflowNameFromString() {
	// Start
	t.Equal(FirstPreExecuteContainer, WorkflowNameFromString("first_pre_execute_container"))
	t.Equal(FirstPreExecuteService, WorkflowNameFromString("first_pre_execute_service"))
	t.Equal(PreExecuteContainer, WorkflowNameFromString("pre_execute_container"))
	t.Equal(PreExecuteService, WorkflowNameFromString("pre_execute_service"))
	t.Equal(PostExecuteContainer, WorkflowNameFromString("post_execute_container"))
	t.Equal(PostExecuteService, WorkflowNameFromString("post_execute_service"))
	t.Equal(FirstPostExecuteContainer, WorkflowNameFromString("first_post_execute_container"))
	t.Equal(FirstPostExecuteService, WorkflowNameFromString("first_post_execute_service"))

	// Stop
	t.Equal(PreStopContainer, WorkflowNameFromString("pre_stop_container"))

	// Destroy
	t.Equal(PreDestroyContainer, WorkflowNameFromString("pre_destroy_container"))

	t.Equal(Undefined, WorkflowNameFromString("qwerty"))
}

func (t *WorkflowNameTestSuite) TestString() {
	// Start
	t.Equal("first_pre_execute_container", FirstPreExecuteContainer.String())
	t.Equal("first_pre_execute_service", FirstPreExecuteService.String())
	t.Equal("pre_execute_container", PreExecuteContainer.String())
	t.Equal("pre_execute_service", PreExecuteService.String())
	t.Equal("post_execute_container", PostExecuteContainer.String())
	t.Equal("post_execute_service", PostExecuteService.String())
	t.Equal("first_post_execute_container", FirstPostExecuteContainer.String())
	t.Equal("first_post_execute_service", FirstPostExecuteService.String())

	// Stop
	t.Equal("pre_stop_container", PreStopContainer.String())

	// Destroy
	t.Equal("pre_destroy_container", PreDestroyContainer.String())

	t.Equal("unknown", Undefined.String())
}

// TestWorkflowNames_Order checks that workflows are listed in the order they run. Stop
// and destroy workflows come first because restart and rebuild run them first.
func (t *WorkflowNameTestSuite) TestWorkflowNames_Order() {
	t.Equal([]WorkflowName{
		PreStopContainer,
		PreDestroyContainer,
		FirstPreExecuteContainer,
		FirstPreExecuteService,
		PreExecuteContainer,
		PreExecuteService,
		PostExecuteContainer,
		PostExecuteService,
		FirstPostExecuteContainer,
		FirstPostExecuteService,
	}, WorkflowNames)
}
