package cli

import (
	"errors"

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
			err = ui.Run(paths, cfg)
			if errors.Is(err, ui.ErrNoUI) {
				return problem{
					what: "could not open the window",
					why:  err.Error(),
					fix:  "Rebuild without -tags noui. macOS needs CGO and WKWebView, Linux needs CGO and WebKitGTK, Windows needs the WebView2 Runtime.",
				}
			}
			return err
		},
	}
}
