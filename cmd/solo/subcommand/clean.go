package subcommand

import (
	"github.com/spf13/cobra"

	"github.com/spaulg/solo/internal/pkg/host/app"
	"github.com/spaulg/solo/internal/pkg/host/app/bubbletea/views/workflow_progress"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
)

func NewCleanSubCommand(soloCtx *context.CliContext) *cobra.Command {
	var cleanCmdYes bool

	cleanCmd := &cobra.Command{
		Use:     "clean",
		GroupID: "lifecycle",
		Short:   "Clean the app",
		Long:    "Clean the app",
		Annotations: map[string]string{
			RequireConfigLoadSuccessAnnotation:  "true",
			RequireProjectLoadSuccessAnnotation: "true",
		},
		PreRunE: func(_ *cobra.Command, _ []string) error {
			if err := soloCtx.Project.ReloadWithProfiles([]string{"*"}); err != nil {
				return err
			}

			if !cleanCmdYes {
				if err := confirm("Are you sure you want to clean all state data (including a destruction of the app if running)"); err != nil {
					return err
				}
			}

			return nil
		},
		RunE: soloCtx.ProtectWithLock(func(_ *cobra.Command, _ []string) error {
			projectControl, err := app.ProjectControlFactory(soloCtx)
			if err != nil {
				return err
			}

			var options []workflow_progress.Option
			if cleanCmdYes {
				options = append(options, workflow_progress.WithoutCleanupPause())
			}

			return showProgress(soloCtx, "solo clean", func(awaitCleanup func()) error {
				return projectControl.Clean(true, awaitCleanup)
			}, options...)
		}),
	}

	cleanCmd.Flags().BoolVarP(&cleanCmdYes, "yes", "y", false, "Answer yes non-interactively to confirmation questions")

	return cleanCmd
}
