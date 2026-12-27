package wms

type WorkflowName int

const (
	Undefined WorkflowName = iota
	PreStopContainer
	PreDestroyContainer
	FirstPreExecuteContainer
	FirstPreExecuteService
	PreExecuteContainer
	PreExecuteService
	PostExecuteContainer
	PostExecuteService
	FirstPostExecuteContainer
	FirstPostExecuteService
)

// nolint:gochecknoglobals
var WorkflowNames = []WorkflowName{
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
}

func WorkflowNameFromString(name string) WorkflowName {
	switch name {
	case "pre_stop_container":
		return PreStopContainer
	case "pre_destroy_container":
		return PreDestroyContainer
	case "first_pre_execute_container":
		return FirstPreExecuteContainer
	case "first_pre_execute_service":
		return FirstPreExecuteService
	case "pre_execute_container":
		return PreExecuteContainer
	case "pre_execute_service":
		return PreExecuteService
	case "post_execute_container":
		return PostExecuteContainer
	case "post_execute_service":
		return PostExecuteService
	case "first_post_execute_container":
		return FirstPostExecuteContainer
	case "first_post_execute_service":
		return FirstPostExecuteService
	default:
		return Undefined
	}
}

func (c WorkflowName) String() string {
	switch c {
	case PreStopContainer:
		return "pre_stop_container"
	case PreDestroyContainer:
		return "pre_destroy_container"
	case FirstPreExecuteContainer:
		return "first_pre_execute_container"
	case FirstPreExecuteService:
		return "first_pre_execute_service"
	case PreExecuteContainer:
		return "pre_execute_container"
	case PreExecuteService:
		return "pre_execute_service"
	case PostExecuteContainer:
		return "post_execute_container"
	case PostExecuteService:
		return "post_execute_service"
	case FirstPostExecuteContainer:
		return "first_post_execute_container"
	case FirstPostExecuteService:
		return "first_post_execute_service"
	default:
		return "unknown"
	}
}

func (c WorkflowName) IsServiceWorkflow() bool {
	switch c {
	case FirstPreExecuteService, PreExecuteService, PostExecuteService, FirstPostExecuteService:
		return true
	default:
		return false
	}
}

func (c WorkflowName) IsFirstContainerWorkflow() bool {
	switch c {
	case FirstPreExecuteContainer, FirstPostExecuteContainer:
		return true
	default:
		return false
	}
}
