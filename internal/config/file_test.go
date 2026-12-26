package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadWritesDefault(t *testing.T) {
	paths := Paths{Config: t.TempDir()}
	cfg, err := Load(paths)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != ProviderCloudflare || cfg.Mode != ModePhoneJoin {
		t.Fatalf("%+v", cfg)
	}
	if cfg.Providers.Cloudflare.Mode != "quick" || cfg.Providers.Cloudflare.Name != "bula" {
		t.Fatalf("%+v", cfg.Providers.Cloudflare)
	}
	if _, err := os.Stat(paths.ConfigFile()); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMigratesOldTunnelKey(t *testing.T) {
	paths := Paths{Config: t.TempDir()}
	old := `{
  "tunnel": {
    "provider": "cloudflare",
    "cloudflare": {
      "mode": "named",
      "name": "bula",
      "hostname": "files.example.com",
      "binary": "cloudflared"
    }
  }
}`
	if err := os.MkdirAll(paths.Config, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ConfigFile(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(paths)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != ProviderCloudflare || cfg.Providers.Cloudflare.Mode != "named" {
		t.Fatalf("%+v", cfg)
	}
	if cfg.Providers.Cloudflare.Hostname != "files.example.com" {
		t.Fatalf("host %q", cfg.Providers.Cloudflare.Hostname)
	}
	if cfg.Mode != ModePhoneJoin {
		t.Fatalf("mode %q", cfg.Mode)
	}
}

func TestNormalizeHostnameAndNamedNeedsOne(t *testing.T) {
	cfg := Default()
	cfg.Providers.Cloudflare.Mode = "named"
	cfg.Providers.Cloudflare.Hostname = " https://files.example.com/ "
	cfg = cfg.Normalized()
	if cfg.Providers.Cloudflare.Hostname != "files.example.com" {
		t.Fatalf("host %q", cfg.Providers.Cloudflare.Hostname)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	cfg.Providers.Cloudflare.Hostname = ""
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "hostname") {
		t.Fatalf("got %v", err)
	}
	cfg.Providers.Cloudflare.Hostname = "not a host"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "not a valid hostname") {
		t.Fatalf("got %v", err)
	}
	cfg.Providers.Cloudflare.Hostname = "dev.api.example.com"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "nested") {
		t.Fatalf("got %v", err)
	}
	cfg.Providers.Cloudflare.Hostname = "share.gsntiago.me"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("full hostname rejected before zone check: %v", err)
	}
}

func TestP2PDefaultDoesNotNeedAHostname(t *testing.T) {
	cfg := Default()
	cfg.Provider = ProviderP2P
	cfg.Providers.Cloudflare.Mode = "named"
	if err := cfg.Normalized().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestWormholeAndNgrokAreOptIn(t *testing.T) {
	cfg := Default()
	if cfg.Provider != ProviderCloudflare {
		t.Fatalf("default provider %q", cfg.Provider)
	}
	cfg.Provider = ProviderWormhole
	if err := cfg.Normalized().Validate(); err != nil {
		t.Fatal(err)
	}
	cfg.Providers.Wormhole.Helper = "tcp:relay.example:4001"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	cfg.Providers.Wormhole.Helper = "nope"
	if err := cfg.Validate(); err == nil {
		t.Fatal("accepted a helper without a port")
	}
	cfg = Default()
	cfg.Provider = ProviderNgrok
	if err := cfg.Normalized().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	paths := Paths{Config: t.TempDir()}
	want := Default()
	want.Mode = ModeTokenHandoff
	want.Provider = ProviderP2P
	want.Providers.Cloudflare.Mode = "named"
	want.Providers.Cloudflare.Hostname = "files.example.com"
	want.Network.Port = 8443
	want.Network.Interface = "en0"
	if err := Save(paths, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode != ModeTokenHandoff || got.Provider != ProviderP2P {
		t.Fatalf("%+v", got)
	}
	if got.Providers.Cloudflare.Hostname != "files.example.com" || got.Network.Port != 8443 {
		t.Fatalf("%+v", got)
	}
	data, err := os.ReadFile(paths.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"tunnel"`) {
		t.Fatalf("saved old tunnel key: %s", data)
	}
	if filepath.Base(paths.ConfigFile()) != "config.json" {
		t.Fatalf("file %s", paths.ConfigFile())
	}
}
