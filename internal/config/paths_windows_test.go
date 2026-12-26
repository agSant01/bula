//go:build windows

package config

import (
	"path/filepath"
	"testing"
)

func TestResolveAppDataDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("BULA_HOME", "")
	t.Setenv("BULLA_HOME", "")
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))

	paths, err := Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if paths.Source != SourceAppData {
		t.Fatalf("source = %s", paths.Source)
	}
	if paths.Config != filepath.Join(home, "AppData", "Roaming", "bula") {
		t.Fatalf("config = %s", paths.Config)
	}
	if paths.Data != filepath.Join(home, "AppData", "Local", "bula", "data") {
		t.Fatalf("data = %s", paths.Data)
	}
}
