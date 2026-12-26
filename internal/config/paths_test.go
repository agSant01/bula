package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveXDGDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BULLA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("XDG_RUNTIME_DIR", "")

	paths, err := Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if paths.Source != SourceXDG {
		t.Fatalf("source = %s", paths.Source)
	}
	if paths.Config != filepath.Join(home, ".config", "bula") {
		t.Fatalf("config = %s", paths.Config)
	}
	if paths.TunnelYAML() != filepath.Join(home, ".config", "bula", "bula.yml") {
		t.Fatalf("tunnel yaml = %s", paths.TunnelYAML())
	}
	if paths.Data != filepath.Join(home, ".local", "share", "bula") {
		t.Fatalf("data = %s", paths.Data)
	}
	if paths.State != filepath.Join(home, ".local", "state", "bula") {
		t.Fatalf("state = %s", paths.State)
	}
	if paths.Cache != filepath.Join(home, ".cache", "bula") {
		t.Fatalf("cache = %s", paths.Cache)
	}
}

func TestResolveXDGOverrides(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BULLA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg-config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "xdg-data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "xdg-state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "xdg-cache"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "xdg-run"))

	paths, err := Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if paths.Config != filepath.Join(home, "xdg-config", "bula") {
		t.Fatalf("config = %s", paths.Config)
	}
	if paths.Runtime != filepath.Join(home, "xdg-run", "bula") {
		t.Fatalf("runtime = %s", paths.Runtime)
	}
}

func TestResolveHomeOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BULLA_HOME", filepath.Join(home, "from-env"))

	paths, err := Resolve(filepath.Join(home, "from-flag"))
	if err != nil {
		t.Fatal(err)
	}
	if paths.Source != SourceFlagHome {
		t.Fatalf("source = %s", paths.Source)
	}
	root := filepath.Join(home, "from-flag")
	if paths.Config != filepath.Join(root, "config") {
		t.Fatalf("config = %s", paths.Config)
	}
	if paths.Data != filepath.Join(root, "data") {
		t.Fatalf("data = %s", paths.Data)
	}
}

func TestEnsureDoesNotCreateDotBulla(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BULLA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("XDG_RUNTIME_DIR", "")

	paths, err := Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".bulla")); !os.IsNotExist(err) {
		t.Fatal("created ~/.bulla")
	}
	if _, err := os.Stat(paths.Config); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureMigratesLegacyBullaDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BULLA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("XDG_RUNTIME_DIR", "")

	legacy := filepath.Join(home, ".config", "bulla")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(legacy, "config.json")
	if err := os.WriteFile(cfg, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	paths, err := Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "bulla")); !os.IsNotExist(err) {
		t.Fatal("left ~/.config/bulla")
	}
	got := filepath.Join(paths.Config, "config.json")
	if _, err := os.Stat(got); err != nil {
		t.Fatal(err)
	}
}
