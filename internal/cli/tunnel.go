package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/gsantiago/bulla/internal/config"
	"github.com/gsantiago/bulla/internal/tunnel/cloudflare"
)

func newTunnelCmd(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tunnel",
		Short: "Inspect tunnel provider configuration",
		Args:  cobra.ArbitraryArgs,
		RunE:  runGroup,
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Show the configured tunnel provider",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, cfg, err := loadRuntime(opts)
			if err != nil {
				return err
			}
			fmt.Printf("provider: %s\n", cfg.Provider)
			fmt.Printf("mode: %s\n", cfg.Mode)
			fmt.Printf("network.port: %d\n", cfg.Network.Port)
			if cfg.Network.Interface != "" {
				fmt.Printf("network.interface: %s\n", cfg.Network.Interface)
			}
			fmt.Printf("cloudflare.mode: %s\n", cfg.Providers.Cloudflare.Mode)
			fmt.Printf("cloudflare.name: %s\n", cfg.Providers.Cloudflare.Name)
			if cfg.Providers.Cloudflare.Mode == "named" {
				fmt.Printf("cloudflare.hostname: %s\n", cfg.Providers.Cloudflare.Hostname)
				fmt.Printf("cloudflare.ingress: %s\n", paths.TunnelYAML())
				printHostnameWarning(cfg)
			}
			fmt.Printf("cloudflare.binary: %s\n", cfg.Providers.Cloudflare.Binary)
			helper := cfg.Providers.Wormhole.Helper
			if helper == "" {
				helper = "tcp:transit.magic-wormhole.io:4001 (default, volunteer)"
			}
			fmt.Printf("wormhole.helper: %s\n", helper)
			fmt.Printf("ngrok.binary: %s\n", cfg.Providers.Ngrok.Binary)
			if cfg.Providers.Ngrok.Domain != "" {
				fmt.Printf("ngrok.domain: %s\n", cfg.Providers.Ngrok.Domain)
			}
			return nil
		},
	})
	return cmd
}

func printHostnameWarning(cfg config.File) {
	zone, err := cloudflare.OriginZone()
	if zone != "" {
		fmt.Printf("cloudflare.zone: %s\n", zone)
	}
	host := cfg.Providers.Cloudflare.Hostname
	if err := cloudflare.CheckHostname(host, zone); err != nil {
		fmt.Printf("warning: %s\n", err.Error())
		return
	}
	if err != nil && zone == "" {
		fmt.Println("warning: could not read the domain from cloudflared login, so Bula could not check whether this hostname would become nested")
	}
}
