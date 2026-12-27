package subcommand

import (
	"errors"
	"os"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	commoncontainer "github.com/spaulg/solo/internal/pkg/common/domain/container"
	commonworkflow "github.com/spaulg/solo/internal/pkg/common/domain/wms"
	"github.com/spaulg/solo/internal/pkg/entrypoint/app"
	"github.com/spaulg/solo/internal/pkg/entrypoint/app/context"
)

func NewEntrypointCommand(entrypointCtx *context.EntrypointContext) *cobra.Command {
	return &cobra.Command{
		Use:                "entrypoint",
		Short:              "Container entrypoint",
		Long:               "Container entrypoint",
		DisableFlagParsing: true,
		Args:               cobra.ArbitraryArgs,
		Run: func(_ *cobra.Command, _ []string) {
			workflowRunner, err := app.WorkflowRunnerFactory(entrypointCtx)
			if err != nil {
				panic(err)
			}

			defer workflowRunner.Close()

			if !isServiceBuilt() {
				if err := workflowRunner.Execute(commonworkflow.FirstPreExecuteContainer); err != nil {
					panic(err)
				}
			}

			if err := workflowRunner.Execute(commonworkflow.FirstPreExecuteService); err != nil {
				panic(err)
			}

			if err := workflowRunner.Execute(commonworkflow.PreExecuteContainer); err != nil {
				panic(err)
			}

			if err := workflowRunner.Execute(commonworkflow.PreExecuteService); err != nil {
				panic(err)
			}

			err = forkAndExecute(os.Args[2:])
			panic(err)
		},
	}
}

func forkAndExecute(args []string) error {
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		return errors.New("no command specified")
	}

	if []rune(args[0])[0] == '/' {
		// Full path of executable given
		return syscall.Exec(args[0], args, commoncontainer.MaskSoloEnvironment(os.Environ())) // nolint:gosec
	}

	// Shell command
	shellArgs := []string{"/bin/sh", "-c"}
	shellArgs = append(shellArgs, strings.Join(args, " "))

	return syscall.Exec("/bin/sh", shellArgs, commoncontainer.MaskSoloEnvironment(os.Environ())) // nolint:gosec
}

func isServiceBuilt() bool {
	markerFile := "/solo/service/data/first_pre_execute_container_complete"

	if _, err := os.Stat(markerFile); err != nil {
		return false
	}

	return true
}
