//go:build unix

package cloudflare

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeAccountFake(t *testing.T, body string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "cloudflared")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestAccountStatusLoggedIn(t *testing.T) {
	bin := writeAccountFake(t, `echo '[]'`)
	got := AccountStatus(bin)
	if !got.Installed || !got.LoggedIn || got.Detail != "" {
		t.Fatalf("%+v", got)
	}
}

func TestAccountStatusNotLoggedIn(t *testing.T) {
	bin := writeAccountFake(t, `echo 'Error locating origin cert: cert.pem: no such file or directory' >&2; exit 1`)
	got := AccountStatus(bin)
	if !got.Installed || got.LoggedIn || got.Detail != ErrNotLoggedIn.Error() {
		t.Fatalf("%+v", got)
	}
}

func TestAccountStatusMissingBinary(t *testing.T) {
	got := AccountStatus(filepath.Join(t.TempDir(), "missing-cloudflared"))
	if got.Installed || got.LoggedIn || got.Detail != "cloudflared is not installed" {
		t.Fatalf("%+v", got)
	}
}

func TestProbeQuickDoesNotNeedLogin(t *testing.T) {
	bin := writeAccountFake(t, `echo 'Error locating origin cert: cert.pem: no such file or directory' >&2; exit 1`)
	if err := Probe(bin, "quick"); err != nil {
		t.Fatal(err)
	}
	if err := Probe(bin, "named"); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("got %v", err)
	}
}

func TestProbeMissingBinary(t *testing.T) {
	err := Probe(filepath.Join(t.TempDir(), "missing-cloudflared"), "quick")
	if err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("got %v", err)
	}
}

func TestLoginSucceedsWithoutPrintingOutput(t *testing.T) {
	bin := writeAccountFake(t, `exit 0`)
	if err := Login(context.Background(), bin); err != nil {
		t.Fatal(err)
	}
}

func TestLoginMapsFailureWithoutRawOutput(t *testing.T) {
	bin := writeAccountFake(t, `echo 'https://dash.cloudflare.com/argotunnel?callback=secret' >&2; echo 'Error locating origin cert' >&2; exit 1`)
	err := Login(context.Background(), bin)
	if !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("got %v", err)
	}
	if err != nil && (strings.Contains(err.Error(), "http") || strings.Contains(err.Error(), "secret")) {
		t.Fatalf("leaked login output: %v", err)
	}
}
