package container

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	progress2 "github.com/spaulg/solo/internal/pkg/common/domain/container/progress"
	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/infra/container/progress"
	"github.com/spaulg/solo/test/mocks/host/app/events"
	"github.com/spaulg/solo/test/mocks/host/domain/compose"
)

func TestDockerOrchestratorTestSuite(t *testing.T) {
	suite.Run(t, new(DockerOrchestratorTestSuite))
}

type DockerOrchestratorTestSuite struct {
	suite.Suite

	mockEventManager *events.MockEventManager
	mockProject      *compose.MockProject
}

func (t *DockerOrchestratorTestSuite) SetupTest() {
	t.mockEventManager = &events.MockEventManager{}
	t.mockEventManager.On("Publish", mock.Anything)

	t.mockProject = &compose.MockProject{}
	t.mockProject.On("Name").Return("test_project")
	t.mockProject.On("GetDirectory").Return("/project")
	t.mockProject.On("GetGeneratedComposeFilePath").Return("/project/.solo/docker-compose.yml")
	t.mockProject.On("Profiles").Return([]string{"*"})
}

// newOrchestrator returns an orchestrator for which a script takes the place of Docker.
// The script writes the given error output and exits with the given code.
func (t *DockerOrchestratorTestSuite) newOrchestrator(errorOutput string, exitCode string) *DockerOrchestrator {
	directory := t.T().TempDir()
	t.Require().NoError(os.WriteFile(filepath.Join(directory, "stderr"), []byte(errorOutput), 0600))

	script := "#!/bin/sh\ncat '" + filepath.Join(directory, "stderr") + "' >&2\nexit " + exitCode + "\n"
	scriptPath := filepath.Join(directory, "docker")
	t.Require().NoError(os.WriteFile(scriptPath, []byte(script), 0700)) // nolint:gosec

	return NewDockerOrchestrator(
		slog.New(slog.DiscardHandler),
		&domain.Config{},
		t.mockProject,
		t.mockEventManager,
		scriptPath,
	)
}

func (t *DockerOrchestratorTestSuite) published() []any {
	var published []any
	for _, call := range t.mockEventManager.Calls {
		published = append(published, call.Arguments.Get(0))
	}

	return published
}

// assertFailurePublished checks that an error message was the last event published.
func (t *DockerOrchestratorTestSuite) assertFailurePublished(startedAt time.Time, message string) {
	published := t.published()
	t.Require().NotEmpty(published)

	event, ok := published[len(published)-1].(*progress.OrchestratorFailedEvent)
	t.Require().True(ok, "%T", published[len(published)-1])
	t.Equal(message, event.Message)
	t.WithinRange(event.OccurredAt, startedAt, time.Now())
}

func (t *DockerOrchestratorTestSuite) TestComposeUp_PublishesEveryMessage() {
	const count = 500

	lines := strings.Repeat(`{"id":"Network test_project_default","status":"Working","text":"Creating"}`+"\n", count)
	lines += `{"id":"Container test_project-php-1","status":"Done","text":"Started"}` + "\n"
	startedAt := time.Now()

	t.NoError(t.newOrchestrator(lines, "0").ComposeUp([]string{"php"}))

	published := t.published()
	t.Require().Len(published, count+1)

	last, ok := published[count].(*progress.ComposeProgressEvent)
	t.Require().True(ok)
	t.Equal("php-1", last.ProjectEntityName)
	t.Equal(progress2.Start, last.Action)
	t.Equal(progress2.Complete, last.Status)
	t.WithinRange(last.OccurredAt, startedAt, time.Now())
}

func (t *DockerOrchestratorTestSuite) TestComposeUp_PublishesError() {
	startedAt := time.Now()

	err := t.newOrchestrator(
		`{"id":"Image test_project-php","status":"Working","text":"Building"}`+"\n"+
			`{"error":true,"message":"failed to solve\nexit code: 3\n"}`+"\n",
		"3",
	).ComposeUp([]string{"php"})

	t.EqualError(err, "exit status 3")
	t.Len(t.published(), 2)
	t.assertFailurePublished(startedAt, "failed to solve\nexit code: 3")
}

func (t *DockerOrchestratorTestSuite) TestComposeUp_PublishesLongError() {
	message := strings.Repeat("a", 200*1024)
	startedAt := time.Now()

	orchestrator := t.newOrchestrator(`{"error":true,"message":"`+message+`"}`+"\n", "1")

	// Docker cannot exit until all of its output is read
	result := make(chan error, 1)
	go func() {
		result <- orchestrator.ComposeUp([]string{"php"})
	}()

	select {
	case err := <-result:
		t.EqualError(err, "exit status 1")
		t.assertFailurePublished(startedAt, message)
	case <-time.After(5 * time.Second):
		t.Fail("Timed out waiting for the command to end")
	}
}

func (t *DockerOrchestratorTestSuite) TestComposeUp_IgnoresOtherOutput() {
	t.NoError(t.newOrchestrator("not JSON\n{\"level\":\"warning\",\"msg\":\"obsolete\"}\n", "0").ComposeUp(nil))

	t.Empty(t.published())
}

func (t *DockerOrchestratorTestSuite) TestServicesStatus_PublishesError() {
	startedAt := time.Now()

	status, err := t.newOrchestrator("failed to connect to the docker API\n", "1").ServicesStatus([]string{"php"})

	t.Nil(status)
	t.EqualError(err, "exit status 1")
	t.assertFailurePublished(startedAt, "failed to connect to the docker API")
}

func (t *DockerOrchestratorTestSuite) TestStartCommand_PublishesError() {
	startedAt := time.Now()

	err := t.newOrchestrator("No such container: php-1\n", "1").StartCommand("php-1", []string{"true"})

	t.EqualError(err, "exit status 1")
	t.assertFailurePublished(startedAt, "No such container: php-1")
}

func (t *DockerOrchestratorTestSuite) TestStartCommand_PublishesNothingOnSuccess() {
	t.NoError(t.newOrchestrator("a warning\n", "0").StartCommand("php-1", []string{"true"}))

	t.Empty(t.published())
}
