//go:build unix

package cloudflare

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gsantiago/bulla/internal/tunnel"
)

// fake stands in for cloudflared: list/create/route for named setup, then a
// noisy run that would fill a pipe if we stopped reading.
const fake = `#!/bin/sh
echo "$*" >> "${ARGS_LOG:-/dev/null}"
for a in "$@"; do
	[ "$a" = json ] && { echo "${LIST_JSON:-[]}"; exit 0; }
	[ "$a" = create ] && { echo created; exit 0; }
	[ "$a" = dns ] && { echo routed; exit 0; }
done
echo "$LINE" >&2
echo "INF Registered tunnel connection connIndex=0" >&2
i=0
while [ $i -lt 3000 ]; do echo "a log line that is long enough to fill up a pipe in the end" >&2; i=$((i+1)); done
touch "$DONE"
exec sleep 60
`

func writeFake(t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "cloudflared")
	if err := os.WriteFile(bin, []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestStart(t *testing.T) {
	for _, tt := range []struct {
		cfg  Config
		line string
		want string
	}{
		{Config{Mode: "quick"}, "INF |  https://some-words.trycloudflare.com  |", "https://some-words.trycloudflare.com"},
		{Config{Mode: "named", Hostname: "files.example.com", IngressFile: filepath.Join(t.TempDir(), "bula.yml")}, "INF Starting tunnel", "https://files.example.com"},
	} {
		t.Run(tt.cfg.Mode, func(t *testing.T) {
			dir := t.TempDir()
			done := filepath.Join(dir, "done")
			tt.cfg.Binary = writeFake(t, dir)
			t.Setenv("LINE", tt.line)
			t.Setenv("DONE", done)
			t.Setenv("ARGS_LOG", filepath.Join(dir, "args"))
			t.Setenv("LIST_JSON", `[{"name":"bula"}]`)
			tun := New(tt.cfg)
			tun.published = func(context.Context, string) bool { return true }
			tun.zone = func() (string, error) { return "example.com", nil }
			if err := tun.Start(context.Background(), "https://127.0.0.1:1"); err != nil {
				t.Fatal(err)
			}
			defer tun.Stop()
			if got := tun.PublicURL(); got != tt.want {
				t.Fatalf("url %s", got)
			}
			for range 100 {
				if _, err := os.Stat(done); err == nil {
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
			t.Fatal("cloudflared blocked on its log")
		})
	}
}

func TestNamedCreatesOwnTunnelAndConfig(t *testing.T) {
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "args")
	t.Setenv("ARGS_LOG", argsLog)
	t.Setenv("LIST_JSON", `[]`)
	t.Setenv("LINE", "INF Starting tunnel")
	t.Setenv("DONE", filepath.Join(dir, "done"))
	ingress := filepath.Join(dir, "bula.yml")
	tun := New(Config{Mode: "named", Hostname: "bula.example.com", Binary: writeFake(t, dir), IngressFile: ingress})
	tun.published = func(context.Context, string) bool { return true }
	tun.zone = func() (string, error) { return "example.com", nil }
	if err := tun.Start(context.Background(), "https://127.0.0.1:8443"); err != nil {
		t.Fatal(err)
	}
	defer tun.Stop()
	logged, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	text := string(logged)
	for _, want := range []string{"create bula", "route dns --overwrite-dns bula bula.example.com", "--config", "run bula"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %q", want, text)
		}
	}
	if strings.Contains(text, "--url") {
		t.Error("named mode still passed --url")
	}
	if tun.configPath != ingress {
		t.Fatalf("config path %s", tun.configPath)
	}
	cfg, err := os.ReadFile(tun.configPath)
	if err != nil {
		t.Fatal(err)
	}
	body := string(cfg)
	for _, want := range []string{"tunnel: bula", "bula.example.com", "https://127.0.0.1:8443", "noTLSVerify: true", "http_status:404"} {
		if !strings.Contains(body, want) {
			t.Errorf("config missing %q in %s", want, body)
		}
	}
	if err := tun.Stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ingress); err != nil {
		t.Fatalf("ingress should last after stop: %v", err)
	}
}

func TestNamedSkipsCreateWhenTunnelExists(t *testing.T) {
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "args")
	t.Setenv("ARGS_LOG", argsLog)
	t.Setenv("LIST_JSON", `[{"name":"bula"}]`)
	t.Setenv("LINE", "INF Starting tunnel")
	t.Setenv("DONE", filepath.Join(dir, "done"))
	tun := New(Config{Mode: "named", Hostname: "bula.example.com", Binary: writeFake(t, dir), IngressFile: filepath.Join(dir, "bula.yml")})
	tun.zone = func() (string, error) { return "example.com", nil }
	if err := tun.Start(context.Background(), "https://127.0.0.1:1"); err != nil {
		t.Fatal(err)
	}
	defer tun.Stop()
	logged, _ := os.ReadFile(argsLog)
	if strings.Contains(string(logged), "create ") {
		t.Errorf("created a tunnel that already existed: %s", logged)
	}
}

func TestLimitedByCloudflare(t *testing.T) {
	for name, script := range map[string]string{
		"refused":    "echo 'quick tunnel provisioning failed with status 429' >&2; exit 1",
		"not in DNS": "echo 'https://some-words.trycloudflare.com' >&2; echo 'Registered tunnel connection' >&2; exec sleep 60",
	} {
		t.Run(name, func(t *testing.T) {
			binary := filepath.Join(t.TempDir(), "cloudflared")
			if err := os.WriteFile(binary, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			tun := New(Config{Binary: binary})
			tun.published = func(context.Context, string) bool { return false }
			began := time.Now()
			if err := tun.Start(context.Background(), "https://127.0.0.1:1"); !errors.Is(err, tunnel.ErrBusy) {
				t.Fatalf("got %v", err)
			}
			if time.Since(began) > 10*time.Second {
				t.Fatal("waited although cloudflared had quit")
			}
		})
	}
}

func TestNamedRejectsHostnameOutsideZone(t *testing.T) {
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "args")
	t.Setenv("ARGS_LOG", argsLog)
	t.Setenv("LIST_JSON", `[{"name":"bula"}]`)
	tun := New(Config{Mode: "named", Hostname: "share.gsntiago.me", Binary: writeFake(t, dir), IngressFile: filepath.Join(dir, "bula.yml")})
	tun.zone = func() (string, error) { return "gsantiago.me", nil }
	err := tun.Start(context.Background(), "https://127.0.0.1:1")
	if !errors.Is(err, ErrHostname) || !strings.Contains(err.Error(), "share.gsntiago.me.gsantiago.me") {
		t.Fatalf("got %v", err)
	}
	if logged, _ := os.ReadFile(argsLog); strings.Contains(string(logged), "route dns") {
		t.Errorf("routed a nested hostname: %s", logged)
	}
}

func TestNamedRejectsNestedHostname(t *testing.T) {
	dir := t.TempDir()
	tun := New(Config{Mode: "named", Hostname: "dev.api.example.com", Binary: writeFake(t, dir), IngressFile: filepath.Join(dir, "bula.yml")})
	tun.zone = func() (string, error) { return "example.com", nil }
	err := tun.Start(context.Background(), "https://127.0.0.1:1")
	if !errors.Is(err, ErrHostname) || !strings.Contains(err.Error(), "nested under example.com") {
		t.Fatalf("got %v", err)
	}
}

func TestNamedRejectsRoutedCNAMEMismatch(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "cloudflared")
	script := `#!/bin/sh
echo "$*" >> "${ARGS_LOG:-/dev/null}"
for a in "$@"; do
	[ "$a" = json ] && { echo '[{"name":"bula"}]'; exit 0; }
	[ "$a" = dns ] && { echo 'INF Added CNAME share.gsntiago.me.gsantiago.me which will route to this tunnel'; exit 0; }
done
exit 0
`
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	tun := New(Config{Mode: "named", Hostname: "share.gsntiago.me", Binary: bin, IngressFile: filepath.Join(dir, "bula.yml")})
	tun.zone = func() (string, error) { return "", errors.New("unknown") }
	err := tun.Start(context.Background(), "https://127.0.0.1:1")
	if !errors.Is(err, ErrHostname) || !strings.Contains(err.Error(), "share.gsntiago.me.gsantiago.me") {
		t.Fatalf("got %v", err)
	}
}

func TestFindBinaryOutsidePATH(t *testing.T) {
	dir := t.TempDir()
	want := filepath.Join(dir, "cloudflared")
	if err := os.WriteFile(want, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	if got := findBinary("cloudflared", []string{dir}); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := findBinary("cloudflared", nil); got != "cloudflared" {
		t.Errorf("missing binary became %q", got)
	}
}
