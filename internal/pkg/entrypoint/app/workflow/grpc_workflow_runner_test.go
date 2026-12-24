package workflow

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/spaulg/solo/internal/pkg/entrypoint/app/context"
)

func TestGrpcWorkflowRunnerTestSuite(t *testing.T) {
	suite.Run(t, new(GrpcWorkflowRunnerTestSuite))
}

type GrpcWorkflowRunnerTestSuite struct {
	suite.Suite

	runner *GrpcWorkflowRunner
	stdout strings.Builder
	stderr strings.Builder
}

func (t *GrpcWorkflowRunnerTestSuite) SetupTest() {
	t.runner = &GrpcWorkflowRunner{
		entrypointCtx: &context.EntrypointContext{
			Logger: slog.New(slog.DiscardHandler),
		},
	}

	t.stdout.Reset()
	t.stderr.Reset()
}

// collect records streamed output. It is deliberately not synchronised, so the
// race detector reports any concurrent call.
func (t *GrpcWorkflowRunnerTestSuite) collect(stdout string, stderr string) error {
	t.stdout.WriteString(stdout)
	t.stderr.WriteString(stderr)

	return nil
}

// executeUntilReceived runs a command that writes to one stream, then exits with 3
// unless that output is received while the command is still running.
func (t *GrpcWorkflowRunnerTestSuite) executeUntilReceived(redirect string) uint32 {
	receivedFile := filepath.Join(t.T().TempDir(), "received")
	script := `echo first ` + redirect + `
		i=0
		while [ ! -f "$1" ]; do
			i=$((i+1)); [ "$i" -gt 40 ] && exit 3
			sleep 0.05
		done
		echo second ` + redirect

	exitCode, err := t.runner.execute("/bin/sh", []string{"-c", script, "sh", receivedFile}, "", func(stdout string, stderr string) error {
		if strings.Contains(stdout+stderr, "first") {
			t.NoError(os.WriteFile(receivedFile, nil, 0600))
		}

		return t.collect(stdout, stderr)
	})

	t.NoError(err)

	return exitCode
}

func (t *GrpcWorkflowRunnerTestSuite) TestExecute_StreamsStdoutWhileRunning() {
	t.Equal(uint32(0), t.executeUntilReceived(""))
	t.Equal("first\nsecond\n", t.stdout.String())
	t.Empty(t.stderr.String())
}

func (t *GrpcWorkflowRunnerTestSuite) TestExecute_StreamsStderrWhileRunning() {
	t.Equal(uint32(0), t.executeUntilReceived(">&2"))
	t.Empty(t.stdout.String())
	t.Equal("first\nsecond\n", t.stderr.String())
}

func (t *GrpcWorkflowRunnerTestSuite) TestExecute_StreamsBothOutputsInFull() {
	script := `head -c 300000 /dev/zero | tr '\0' a; head -c 300000 /dev/zero | tr '\0' b >&2; exit 7`

	exitCode, err := t.runner.execute("/bin/sh", []string{"-c", script}, "", t.collect)

	t.NoError(err)
	t.Equal(uint32(7), exitCode)
	t.Equal(strings.Repeat("a", 300000), t.stdout.String())
	t.Equal(strings.Repeat("b", 300000), t.stderr.String())
}

func (t *GrpcWorkflowRunnerTestSuite) TestExecute_KeepsSplitCharactersWhole() {
	// The two bytes of é are written separately, so are read separately
	script := `printf 'caf\303'; sleep 0.2; printf '\251\n'`

	exitCode, err := t.runner.execute("/bin/sh", []string{"-c", script}, "", func(stdout string, stderr string) error {
		t.Equal(strings.ToValidUTF8(stdout, ""), stdout)

		return t.collect(stdout, stderr)
	})

	t.NoError(err)
	t.Equal(uint32(0), exitCode)
	t.Equal("café\n", t.stdout.String())
}

func (t *GrpcWorkflowRunnerTestSuite) TestExecute_CommandFinishesWhenStreamingFails() {
	script := `head -c 300000 /dev/zero; exit 5`

	exitCode, err := t.runner.execute("/bin/sh", []string{"-c", script}, "", func(_ string, _ string) error {
		return errors.New("stream closed")
	})

	t.NoError(err)
	t.Equal(uint32(5), exitCode)
}
