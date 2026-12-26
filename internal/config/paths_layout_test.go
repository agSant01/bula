package config

import (
	"path/filepath"
	"testing"
)

func TestResolveHomeOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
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

func TestAppDataLayout(t *testing.T) {
	home := t.TempDir()
	roaming := filepath.Join(home, "Roaming")
	local := filepath.Join(home, "Local")
	t.Setenv("APPDATA", roaming)
	t.Setenv("LOCALAPPDATA", local)
	p := appDataLayout(home)
	if p.Source != SourceAppData {
		t.Fatalf("source = %s", p.Source)
	}
	if p.Config != filepath.Join(roaming, "bula") {
		t.Fatalf("config = %s", p.Config)
	}
	if p.Data != filepath.Join(local, "bula", "data") {
		t.Fatalf("data = %s", p.Data)
	}
	if p.State != filepath.Join(local, "bula", "state") {
		t.Fatalf("state = %s", p.State)
	}
	if p.Cache != filepath.Join(local, "bula", "cache") {
		t.Fatalf("cache = %s", p.Cache)
	}
	if p.Runtime != filepath.Join(local, "bula", "runtime") {
		t.Fatalf("runtime = %s", p.Runtime)
	}
	if p.TunnelYAML() != filepath.Join(roaming, "bula", "bula.yml") {
		t.Fatalf("tunnel yaml = %s", p.TunnelYAML())
	}
}
