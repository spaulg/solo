package workflow

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"unicode/utf8"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	commonworkflow "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/common/infra/grpc/services"
	entrypointcontext "github.com/spaulg/solo/internal/pkg/entrypoint/app/context"
)

const FirstPreExecuteContainerCompleteMetadataKey = "first_pre_execute_container_complete"
const FirstPostExecuteContainerCompleteMetadataKey = "first_post_execute_container_complete"

type GrpcWorkflowRunner struct {
	entrypointCtx  *entrypointcontext.EntrypointContext
	conn           *grpc.ClientConn
	workflowClient services.WorkflowClient
	metadataState  *MetadataState
}

type WorkflowStream grpc.BidiStreamingClient[services.RunWorkflowStreamRequest, services.WorkflowStreamResponse]

func NewGrpcWorkflowRunner(
	entrypointCtx *entrypointcontext.EntrypointContext,
	credentialsBuilder Builder,
	workflowServerHost string,
	metadataState *MetadataState,
) (*GrpcWorkflowRunner, error) {
	entrypointCtx.Logger.Info("Connect to grpc server")

	creds, err := credentialsBuilder.Build()
	if err != nil {
		return nil, err
	}

	conn, err := grpc.NewClient(workflowServerHost, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}

	entrypointCtx.Logger.Info("Creating new service client")
	client := services.NewWorkflowClient(conn)

	return &GrpcWorkflowRunner{
		entrypointCtx:  entrypointCtx,
		conn:           conn,
		workflowClient: client,
		metadataState:  metadataState,
	}, nil
}

func (t *GrpcWorkflowRunner) Execute(workflowName commonworkflow.WorkflowName) error {
	stream, err := t.buildStream()
	if err != nil {
		return err
	}

	defer func(stream WorkflowStream) {
		err := stream.CloseSend()
		if err != nil {
			t.entrypointCtx.Logger.Error("Failed to close GRPC stream")
		}
	}(stream)

	if err := stream.Send(&services.RunWorkflowStreamRequest{
		Request: &services.RunWorkflowStreamRequest_RunRequest{
			RunRequest: &services.WorkflowRunRequest{
				WorkflowName: workflowName.String(),
			},
		},
	}); err != nil {
		return err
	}

	for {
		instruction, err := stream.Recv()
		if err == io.EOF {
			break
		} else if err != nil {
			return err
		}

		switch instruction.Action {
		case services.WorkflowAction_RUN_COMMAND_ACTION:
			t.entrypointCtx.Logger.Info("Running command", slog.String("command", instruction.RunCommand.Command), slog.Any("args", instruction.RunCommand.Arguments))

			exitCode, err := t.execute(
				instruction.RunCommand.Command,
				instruction.RunCommand.Arguments,
				instruction.RunCommand.WorkingDirectory,
				func(stdout string, stderr string) error {
					t.entrypointCtx.Logger.Info("Command output", slog.String("stdout", stdout))
					t.entrypointCtx.Logger.Info("Command output", slog.String("stderr", stderr))

					if err := stream.Send(&services.RunWorkflowStreamRequest{
						Request: &services.RunWorkflowStreamRequest_StreamRequest{
							StreamRequest: &services.WorkflowStreamRequest{
								Result: services.WorkflowResult_RUN_COMMAND_RESULT,
								RunCommandResult: &services.WorkflowRunResult{
									Stdout: stdout,
									Stderr: stderr,
								},
							},
						},
					}); err != nil {
						return err
					}

					return nil
				},
			)

			if err != nil {
				return err
			}

			if err := stream.Send(&services.RunWorkflowStreamRequest{
				Request: &services.RunWorkflowStreamRequest_StreamRequest{
					StreamRequest: &services.WorkflowStreamRequest{
						Result: services.WorkflowResult_RUN_COMMAND_RESULT,
						RunCommandResult: &services.WorkflowRunResult{
							ExitCode: &exitCode,
						},
					},
				},
			}); err != nil {
				return err
			}

		case services.WorkflowAction_COMPLETE_ACTION:
			switch workflowName {
			case commonworkflow.FirstPreExecuteContainer:
				t.metadataState.Set(FirstPreExecuteContainerCompleteMetadataKey, "true")
			case commonworkflow.FirstPostExecuteContainer:
				t.metadataState.Set(FirstPostExecuteContainerCompleteMetadataKey, "true")
			}

		default:
			return errors.New("unknown action received from workflow stream")
		}
	}

	if err := t.metadataState.SaveToFile(); err != nil {
		return err
	}

	return nil
}

func (t *GrpcWorkflowRunner) Close() error {
	return t.conn.Close()
}

func (t *GrpcWorkflowRunner) buildStream() (WorkflowStream, error) {
	ctx := metadata.NewOutgoingContext(context.Background(), t.metadataState.ExportToGrpcMetadata())
	return t.workflowClient.RunWorkflowStream(ctx)
}

func (t *GrpcWorkflowRunner) execute(
	command string,
	arguments []string,
	workingDirectory string,
	streamOutput func(stdout string, stderr string) error,
) (uint32, error) {
	cmd := exec.Command(command, arguments...)
	cmd.Dir = workingDirectory

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.entrypointCtx.Logger.Error("Error creating stdout pipe", slog.Any("error", err))
		return 0, err
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.entrypointCtx.Logger.Error("Error creating stderr pipe", slog.Any("error", err))
		return 0, err
	}

	err = cmd.Start()
	if err != nil {
		t.entrypointCtx.Logger.Error("Error starting command", slog.Any("error", err))
		return 0, err
	}

	t.streamPipes(stdout, stderr, streamOutput)

	err = cmd.Wait()

	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.entrypointCtx.Logger.Error("Run finished with error", slog.Any("error", err))
		return 0, err
	}

	exitCode := cmd.ProcessState.ExitCode()
	return uint32(exitCode), nil // nolint:gosec
}

// streamPipes streams both outputs until they are closed. Each is read separately
// so a command that is silent on one does not hold back output from the other.
func (t *GrpcWorkflowRunner) streamPipes(
	stdout io.Reader,
	stderr io.Reader,
	streamOutput func(stdout string, stderr string) error,
) {
	// Messages cannot be sent concurrently on the same GRPC stream
	var lock sync.Mutex
	var wg sync.WaitGroup

	wg.Go(func() {
		t.streamPipe("stdout", stdout, func(output string) error {
			lock.Lock()
			defer lock.Unlock()

			return streamOutput(output, "")
		})
	})

	wg.Go(func() {
		t.streamPipe("stderr", stderr, func(output string) error {
			lock.Lock()
			defer lock.Unlock()

			return streamOutput("", output)
		})
	})

	wg.Wait()
}

func (t *GrpcWorkflowRunner) streamPipe(name string, pipe io.Reader, send func(output string) error) {
	buffer := make([]byte, 64*1024)
	pending := 0

	for {
		bytesRead, readErr := pipe.Read(buffer[pending:])
		available := pending + bytesRead

		// Hold back a character split between reads until the rest of it arrives
		complete := available
		if readErr == nil {
			complete -= incompleteSuffixLength(buffer[:available])
		}

		if complete > 0 {
			// GRPC rejects strings that are not valid UTF-8
			if err := send(strings.ToValidUTF8(string(buffer[:complete]), "\uFFFD")); err != nil {
				t.entrypointCtx.Logger.Error("Failed to stream output", slog.String("stream", name), slog.Any("error", err))

				// Keep reading so the command is not blocked by a full pipe
				_, _ = io.Copy(io.Discard, pipe)
				return
			}
		}

		pending = copy(buffer, buffer[complete:available])

		if readErr != nil {
			if readErr != io.EOF {
				t.entrypointCtx.Logger.Error("Error reading from output stream", slog.String("stream", name), slog.Any("error", readErr))
			}

			return
		}
	}
}

// incompleteSuffixLength returns the number of bytes at the end of data that
// start a UTF-8 character but do not complete it.
func incompleteSuffixLength(data []byte) int {
	for length := 1; length < utf8.UTFMax && length <= len(data); length++ {
		suffix := data[len(data)-length:]

		if utf8.RuneStart(suffix[0]) {
			if utf8.FullRune(suffix) {
				return 0
			}

			return length
		}
	}

	return 0
}
