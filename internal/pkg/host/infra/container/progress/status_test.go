package progress

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/suite"

	progress2 "github.com/spaulg/solo/internal/pkg/common/domain/container/progress"
)

func TestStatusTestSuite(t *testing.T) {
	suite.Run(t, new(StatusTestSuite))
}

type StatusTestSuite struct {
	suite.Suite
}

// read returns the event for a line written by Docker Compose, or nil if it is ignored.
func (t *StatusTestSuite) read(line string) *ComposeProgressEvent {
	composeProgress := ComposeProgress{}
	t.Require().NoError(json.Unmarshal([]byte(line), &composeProgress))

	return composeProgress.ToEvent("test_project")
}

func (t *StatusTestSuite) assertRead(
	line string,
	entityType progress2.ProgressEntityTypeName,
	name string,
	action progress2.ComposeProgressAction,
	status progress2.ComposeProgressStatus,
) {
	event := t.read(line)
	t.Require().NotNil(event, "%s", line)

	t.Equal(entityType, event.EntityType, "%s", line)
	t.Equal(name, event.ProjectEntityName, "%s", line)
	t.Equal(action, event.Action, "%s", line)
	t.Equal(status, event.Status, "%s", line)
}

func (t *StatusTestSuite) TestToEvent_Container() {
	const name = "php-1"

	t.assertRead(`{"id":"Container test_project-php-1","status":"Working","text":"Creating"}`,
		progress2.Container, name, progress2.Create, progress2.InProgress)
	t.assertRead(`{"id":"Container test_project-php-1","status":"Done","text":"Created"}`,
		progress2.Container, name, progress2.Create, progress2.Complete)
	t.assertRead(`{"id":"Container test_project-php-1","status":"Working","text":"Starting"}`,
		progress2.Container, name, progress2.Start, progress2.InProgress)
	t.assertRead(`{"id":"Container test_project-php-1","status":"Done","text":"Started"}`,
		progress2.Container, name, progress2.Start, progress2.Complete)
	t.assertRead(`{"id":"Container test_project-php-1","status":"Working","text":"Stopping"}`,
		progress2.Container, name, progress2.Stop, progress2.InProgress)
	t.assertRead(`{"id":"Container test_project-php-1","status":"Done","text":"Stopped"}`,
		progress2.Container, name, progress2.Stop, progress2.Complete)
	t.assertRead(`{"id":"Container test_project-php-1","status":"Working","text":"Removing"}`,
		progress2.Container, name, progress2.Remove, progress2.InProgress)
	t.assertRead(`{"id":"Container test_project-php-1","status":"Done","text":"Removed"}`,
		progress2.Container, name, progress2.Remove, progress2.Complete)
}

func (t *StatusTestSuite) TestToEvent_RecreatedContainerIsCreated() {
	t.assertRead(`{"id":"Container test_project-php-1","status":"Working","text":"Recreate"}`,
		progress2.Container, "php-1", progress2.Create, progress2.InProgress)
	t.assertRead(`{"id":"Container test_project-php-1","status":"Done","text":"Recreated"}`,
		progress2.Container, "php-1", progress2.Create, progress2.Complete)
}

func (t *StatusTestSuite) TestToEvent_NetworkAndVolume() {
	t.assertRead(`{"id":"Network test_project_default","status":"Working","text":"Creating"}`,
		progress2.Network, "default", progress2.Create, progress2.InProgress)
	t.assertRead(`{"id":"Network test_project_default","status":"Done","text":"Removed"}`,
		progress2.Network, "default", progress2.Remove, progress2.Complete)
	t.assertRead(`{"id":"Volume test_project_data","status":"Working","text":"Removing"}`,
		progress2.Volume, "data", progress2.Remove, progress2.InProgress)
	t.assertRead(`{"id":"Volume test_project_data","status":"Done","text":"Created"}`,
		progress2.Volume, "data", progress2.Create, progress2.Complete)
}

func (t *StatusTestSuite) TestToEvent_Image() {
	t.assertRead(`{"id":"Image test_project-php","status":"Working","text":"Building"}`,
		progress2.Image, "php", progress2.Build, progress2.InProgress)
	t.assertRead(`{"id":"Image test_project-php","status":"Done","text":"Built"}`,
		progress2.Image, "php", progress2.Build, progress2.Complete)
	t.assertRead(`{"id":"Image busybox:1.36.0","status":"Working","text":"Pulling"}`,
		progress2.Image, "busybox:1.36.0", progress2.Pull, progress2.InProgress)
	t.assertRead(`{"id":"Image busybox:1.36.0","status":"Done","text":"Pulled"}`,
		progress2.Image, "busybox:1.36.0", progress2.Pull, progress2.Complete)
}

// Docker replaces the action with a message in these.
func (t *StatusTestSuite) TestToEvent_WithoutAction() {
	t.assertRead(`{"id":"Image php:1","status":"Error","text":"Error","details":"no such host"}`,
		progress2.Image, "php:1", progress2.Unknown, progress2.Failed)
	t.assertRead(`{"id":"Container test_project-php-1","status":"Error","text":"Error response from daemon: failed"}`,
		progress2.Container, "php-1", progress2.Unknown, progress2.Failed)
	t.assertRead(`{"id":"Image php:1","status":"Warning","text":"no such host"}`,
		progress2.Image, "php:1", progress2.Unknown, progress2.Complete)
}

func (t *StatusTestSuite) TestToEvent_IgnoresOtherMessages() {
	for _, line := range []string{
		`{}`,
		`{"error":true,"message":"failed to solve"}`,
		`{"level":"warning","msg":"Found orphan containers"}`,
		`{"id":"singlepart","status":"Done","text":"Built"}`,
		`{"id":"Secret test_project-key","status":"Working","text":"Creating"}`,
		`{"id":"Container test_project-php-1","status":"Done","text":"Running"}`,
		`{"id":"a58ecd4f0c86","parent_id":"Image busybox:1.36.0","status":"Done","text":"Pull complete"}`,
		`{"id":"Image layer","parent_id":"Image busybox:1.36.0","status":"Working","text":"Pulling"}`,
	} {
		t.Nil(t.read(line), "%s", line)
	}
}

func (t *StatusTestSuite) TestToEvent_IgnoresHealthChecks() {
	for _, line := range []string{
		`{"id":"Container test_project-php-1","status":"Working","text":"Waiting"}`,
		`{"id":"Container test_project-php-1","status":"Done","text":"Healthy"}`,
		`{"id":"Container test_project-php-1","status":"Done","text":"Exited"}`,
	} {
		t.Nil(t.read(line), "%s", line)
	}
}

func (t *StatusTestSuite) TestToEvent_KeepsFullName() {
	event := t.read(`{"id":"Container test_project-php-1","status":"Working","text":"Creating"}`)

	t.Require().NotNil(event)
	t.Equal("test_project-php-1", event.FullEntityName)
}

func (t *StatusTestSuite) TestToEvent_KeepsNameThatOnlyBeginsLikeProject() {
	t.assertRead(`{"id":"Container test_projects","status":"Working","text":"Creating"}`,
		progress2.Container, "test_projects", progress2.Create, progress2.InProgress)
	t.assertRead(`{"id":"Image test_project/php","status":"Working","text":"Pulling"}`,
		progress2.Image, "test_project/php", progress2.Pull, progress2.InProgress)
}
