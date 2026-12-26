package cli

import (
	"github.com/spf13/cobra"

	"github.com/gsantiago/bulla/internal/ui"
)

func newUICmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "ui",
		Short: "Open the native host window",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, cfg, err := loadRuntime(opts)
			if err != nil {
				return err
			}
			return ui.Run(paths, cfg)
		},
	}
}
