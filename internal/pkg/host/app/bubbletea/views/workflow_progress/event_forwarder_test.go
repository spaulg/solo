package workflow_progress

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/suite"

	workflowcommon "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/messages"
	"github.com/spaulg/solo/internal/pkg/host/app/wms/wf"
	"github.com/spaulg/solo/internal/pkg/host/domain"
)

func TestEventForwarderTestSuite(t *testing.T) {
	suite.Run(t, new(EventForwarderTestSuite))
}

type EventForwarderTestSuite struct {
	suite.Suite

	baseEvent wf.BaseWorkflowEvent
	sent      []tea.Msg
	forwarder *EventForwarder
}

func (t *EventForwarderTestSuite) SetupTest() {
	t.baseEvent = wf.BaseWorkflowEvent{
		OccurredAt:        time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC),
		ServiceName:       "php",
		ContainerName:     "php-1",
		FullContainerName: "test_project-php-1",
		WorkflowName:      workflowcommon.PreExecuteContainer,
	}

	t.sent = nil
	t.forwarder = NewEventForwarder(func(msg tea.Msg) {
		t.sent = append(t.sent, msg)
	})
}

func (t *EventForwarderTestSuite) TestPublish_SendsOutputAsPublished() {
	t.forwarder.Publish(&wf.StepOutputEvent{BaseWorkflowEvent: t.baseEvent, StepID: "a", Stdout: "out", Stderr: "err"})
	t.Equal([]tea.Msg{
		messages.StepOutputReceived{FullContainerName: "test_project-php-1", StepID: "a", Output: "errout"},
	}, t.sent)

	t.forwarder.Publish(&wf.StepOutputEvent{BaseWorkflowEvent: t.baseEvent, StepID: "a", Stdout: "more"})
	t.Len(t.sent, 2)
}

func (t *EventForwarderTestSuite) TestPublish_SendsTimelineEntry() {
	t.forwarder.Publish(&wf.StartedEvent{BaseWorkflowEvent: t.baseEvent})

	t.Equal([]tea.Msg{
		messages.TimelineEntryReceived{Entry: domain.TimelineEntry{
			Time:              t.baseEvent.OccurredAt,
			Kind:              domain.WorkflowStartedEntry,
			Service:           "php",
			Container:         "php-1",
			FullContainerName: "test_project-php-1",
			Workflow:          "pre_execute_container",
		}},
	}, t.sent)
}

func (t *EventForwarderTestSuite) TestPublish_IgnoresOtherEvents() {
	t.forwarder.Publish("not a workflow event")

	t.Empty(t.sent)
}
