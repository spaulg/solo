package subcommand

import (
	"github.com/spf13/cobra"

	"github.com/spaulg/solo/internal/pkg/host/app"
	"github.com/spaulg/solo/internal/pkg/host/app/context"
)

func NewStartCommand(soloCtx *context.CliContext) *cobra.Command {
	var profiles []string

	startCmd := &cobra.Command{
		Use:     "start",
		GroupID: "lifecycle",
		Short:   "Starts your app",
		Long:    "Starts your app",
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

			return showProgress(soloCtx, "solo start", func(_ func()) error {
				return projectControl.Start()
			})
		}),
	}

	startCmd.Flags().StringSliceVarP(&profiles, "profile", "", nil, "Profiles to use for the command.")

	return startCmd
}
