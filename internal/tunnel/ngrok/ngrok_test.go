package ngrok

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fake = `#!/bin/sh
echo "$*" >> "${ARGS_LOG:-/dev/null}"
echo '{"lvl":"info","msg":"started tunnel","url":"https://demo.ngrok-free.app"}'
i=0
while [ $i -lt 2000 ]; do echo "a log line that is long enough to fill up a pipe in the end"; i=$((i+1)); done
exec sleep 60
`

func TestStartReadsPublicURL(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "ngrok")
	if err := os.WriteFile(bin, []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	argsLog := filepath.Join(dir, "args")
	t.Setenv("ARGS_LOG", argsLog)
	tun := New(Config{Binary: bin, Domain: "share.example.com"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := tun.Start(ctx, "https://127.0.0.1:8443"); err != nil {
		t.Fatal(err)
	}
	defer tun.Stop()
	if tun.PublicURL() != "https://demo.ngrok-free.app" {
		t.Fatalf("url %s", tun.PublicURL())
	}
	if tun.Name() != "ngrok" {
		t.Fatalf("name %s", tun.Name())
	}
	body, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	if !strings.Contains(got, "http https://127.0.0.1:8443") || !strings.Contains(got, "--url https://share.example.com") {
		t.Fatalf("args %s", got)
	}
}

func TestLookMissingIsNotInstalled(t *testing.T) {
	_, err := Look(filepath.Join(t.TempDir(), "missing-ngrok"))
	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("got %v", err)
	}
}

func TestProbeMissingBinary(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := Probe(ctx, filepath.Join(t.TempDir(), "missing-ngrok"))
	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("got %v", err)
	}
}

func TestProbeNeedsAuthToken(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("NGROK_AUTHTOKEN", "")
	bin := filepath.Join(home, "ngrok")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := Probe(ctx, bin)
	if !errors.Is(err, errNotLoggedIn) {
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
