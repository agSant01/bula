package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/gsantiago/bula/internal/auth"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
)

func newDoctorCmd(opts *options) *cobra.Command {
	var rotate bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Report FIPS, TLS policy, identity, and resolved config paths",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, cfg, err := loadRuntime(opts)
			if err != nil {
				return err
			}
			st := bcrypto.Current()
			fmt.Printf("fips.enabled: %v\n", st.Enabled)
			fmt.Printf("fips.module: %s\n", st.Version)
			fmt.Println("fips.cmvp: 5581")
			fmt.Println("fips.note: FIPS 140-3 module v1.26.0 in-process; product is not a full compliance claim")
			fmt.Println("tls.min: 1.3")
			fmt.Println("tls.max: 1.3")
			fmt.Println("tls.cipher: TLS_AES_256_GCM_SHA384")
			fmt.Println("p2p.kex: MLKEM1024")
			fmt.Println("p2p.auth: MLDSA87")
			fmt.Println("p2p.tcp: TLS1.3 MLKEM1024 MLDSA87 AES_256_GCM_SHA384 (CNSA-shaped; no QUIC Initial)")
			fmt.Println("p2p.quic: 1-RTT same algorithms; QUIC Initial AES-128-GCM (RFC 9001, not CNSA)")
			fmt.Println("browser.kex: MLKEM1024, SecP384r1MLKEM1024, X25519MLKEM768")
			fmt.Println("browser.kex.pqc: hybrid ML-KEM is PQC Secure (key agreement only, not CNSA 2.0)")
			fmt.Println("browser.cert: P-384 ECDSA (classical signature)")
			fmt.Println("p2p.cert: MLDSA87 (post-quantum signature)")
			fmt.Println("profile.p2p: TLS1.3 MLKEM1024 MLDSA87 AES_256_GCM_SHA384")
			fmt.Println("profile.browser: TLS1.3 hybrid-PQC AES_256_GCM_SHA384 (not CNSA 2.0)")
			fmt.Println("pqc.note: PQC Secure means post-quantum key agreement. CNSA 2.0 is the full NSA suite. See docs/security.md")
			if cfg.Provider == "ngrok" {
				fmt.Println("ngrok.tls: terminating http (not passthrough, not CNSA 2.0)")
			}
			id, err := auth.LoadOrCreateInstance(paths.Data)
			if err != nil {
				return err
			}
			fmt.Printf("instance.id: %s\n", id)
			identity, err := loadOrRotateIdentity(paths.Data, id, rotate)
			if err != nil {
				return err
			}
			fmt.Printf("identity.name: %s\n", identity.Name)
			fmt.Printf("identity.fingerprint: %s\n", identity.Fingerprint())
			if prev := identity.PreviousFingerprint(); prev != "" {
				fmt.Printf("identity.previous: %s\n", prev)
				fmt.Printf("identity.previousUntil: %s\n", identity.PreviousUntil().UTC().Format("2006-01-02T15:04:05Z"))
			}
			fmt.Println("identity.note: SHA-384 of the ML-DSA-87 public key. Not a login. Rotate with bula doctor --rotate-identity. A live share keeps the old identity until it stops. After the overlap, old fingerprints stop matching.")
			fmt.Printf("config.source: %s\n", paths.Source)
			fmt.Printf("config.dir: %s\n", paths.Config)
			fmt.Printf("config.file: %s\n", paths.ConfigFile())
			fmt.Printf("tunnel.ingress: %s\n", paths.TunnelYAML())
			fmt.Printf("data.dir: %s\n", paths.Data)
			fmt.Printf("state.dir: %s\n", paths.State)
			fmt.Printf("cache.dir: %s\n", paths.Cache)
			fmt.Printf("runtime.dir: %s\n", paths.Runtime)
			fmt.Printf("mode: %s\n", cfg.Mode)
			fmt.Printf("provider: %s\n", cfg.Provider)
			fmt.Printf("network.port: %d\n", cfg.Network.Port)
			fmt.Printf("network.interface: %s\n", cfg.Network.Interface)
			return nil
		},
	}
	cmd.Flags().BoolVar(&rotate, "rotate-identity", false, "generate a new ML-DSA identity; old fingerprints stop matching after the overlap")
	return cmd
}

func loadOrRotateIdentity(dataDir, name string, rotate bool) (*bcrypto.Identity, error) {
	if rotate {
		return bcrypto.RotateIdentity(dataDir, name)
	}
	return bcrypto.LoadNamedIdentity(dataDir, name)
}
