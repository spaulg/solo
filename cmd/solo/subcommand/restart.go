package subcommand

import (
	"github.com/spf13/cobra"

	"github.com/spaulg/solo/internal/pkg/host/app"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
)

func NewRestartCommand(soloCtx *context.CliContext) *cobra.Command {
	var profiles []string

	restartCmd := &cobra.Command{
		Use:     "restart",
		GroupID: "lifecycle",
		Short:   "Restarts your app",
		Long:    "Restarts your app",
		Annotations: map[string]string{
			RequireConfigLoadSuccessAnnotation:  "true",
			RequireProjectLoadSuccessAnnotation: "true",
		},
		PreRunE: func(_ *cobra.Command, _ []string) error {
			return soloCtx.Project.ReloadWithProfiles(profiles)
		},
		RunE: soloCtx.ProtectWithLock(func(_ *cobra.Command, _ []string) error {
			projectControl, err := app.ProjectControlFactory(soloCtx)
			if err != nil {
				return err
			}

			return showProgress(soloCtx, "solo restart", func(_ func()) error {
				return projectControl.Restart()
			})
		}),
	}

	restartCmd.Flags().StringSliceVarP(&profiles, "profile", "", nil, "Profiles to use for the command.")

	return restartCmd
}
