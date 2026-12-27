package ngrok

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestProbeMissingBinary(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := Probe(ctx, filepath.Join(t.TempDir(), "missing-ngrok"))
	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("got %v", err)
	}
}

func TestLookMissingIsNotInstalled(t *testing.T) {
	_, err := Look(filepath.Join(t.TempDir(), "missing-ngrok"))
	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("got %v", err)
	}
}

func TestParseURLFromJSONAndText(t *testing.T) {
	if got := parseURL(`{"url":"https://abc.ngrok-free.app"}`); got != "https://abc.ngrok-free.app" {
		t.Fatalf("json %q", got)
	}
	if got := parseURL(`Forwarding  https://abc.ngrok-free.app -> https://localhost:8443`); got != "https://abc.ngrok-free.app" {
		t.Fatalf("text %q", got)
	}
}

func TestNgrokConfigPathsIncludeThisOS(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	got := strings.Join(ngrokConfigPaths(), "\n")
	if !strings.Contains(got, filepath.Join(home, ".config", "ngrok", "ngrok.yml")) {
		t.Fatalf("missing XDG path in %s", got)
	}
	switch runtime.GOOS {
	case "windows":
		if !strings.Contains(got, filepath.Join(home, "AppData", "Local", "ngrok", "ngrok.yml")) {
			t.Fatalf("missing AppData path in %s", got)
		}
	case "darwin":
		if !strings.Contains(got, filepath.Join(home, "Library", "Application Support", "ngrok", "ngrok.yml")) {
			t.Fatalf("missing macOS path in %s", got)
		}
	}
}

// An empty name means the binary called ngrok. The test puts a stand-in
// ngrok first on PATH, so the result does not depend on whether this machine
// has ngrok in one of the install folders Look also searches.
func TestLookEmptyNameUsesNgrok(t *testing.T) {
	dir := t.TempDir()
	name := "ngrok"
	if runtime.GOOS == "windows" {
		name = "ngrok.exe"
	}
	fake := filepath.Join(dir, name)
	if err := os.WriteFile(fake, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	got, err := Look("")
	if err != nil {
		t.Fatalf("Look(\"\"): %v", err)
	}
	if !strings.EqualFold(got, fake) {
		t.Fatalf("Look(\"\") = %q, want %q", got, fake)
	}
}
