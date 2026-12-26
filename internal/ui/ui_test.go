package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gsantiago/bula/internal/config"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
	"github.com/gsantiago/bula/internal/host"
	"github.com/gsantiago/bula/internal/tunnel/cloudflare"
	"github.com/gsantiago/bula/internal/tunnel/ngrok"
)

func TestMain(m *testing.M) {
	bcrypto.UseFakeWrap()
	os.Exit(m.Run())
}

func newService(t *testing.T) (*HostService, string) {
	t.Helper()
	root := t.TempDir()
	file := filepath.Join(root, "hello.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := &HostService{cfg: config.Default(), paths: config.Paths{
		Config:  filepath.Join(root, "config"),
		Data:    filepath.Join(root, "data"),
		State:   filepath.Join(root, "state"),
		Cache:   filepath.Join(root, "cache"),
		Runtime: filepath.Join(root, "runtime"),
	}}
	t.Cleanup(svc.StopShare)
	return svc, file
}

func TestMachineIdentityAndRotate(t *testing.T) {
	svc, _ := newService(t)
	first, err := svc.MachineIdentity()
	if err != nil || first.Fingerprint == "" || first.Name == "" {
		t.Fatalf("%+v, %v", first, err)
	}
	next, err := svc.RotateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if next.Fingerprint == first.Fingerprint {
		t.Fatal("rotation reused the fingerprint")
	}
	if next.PreviousFingerprint != first.Fingerprint {
		t.Fatalf("previous %q, want %q", next.PreviousFingerprint, first.Fingerprint)
	}
	if next.PreviousUntil == 0 {
		t.Fatal("missing overlap")
	}
	view, err := svc.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if view.Identity.Fingerprint != next.Fingerprint {
		t.Fatalf("settings identity %+v", view.Identity)
	}
}

func TestInstanceIDIsThisComputer(t *testing.T) {
	svc, _ := newService(t)
	id, err := svc.Instance()
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.Instance()
	if err != nil || again != id {
		t.Fatalf("got %q, %v, want %q", again, err, id)
	}
	other, _ := newService(t)
	if got, _ := other.Instance(); got == id {
		t.Fatalf("two computers shared %q", id)
	}
}

func TestShareLifecycle(t *testing.T) {
	svc, file := newService(t)
	if svc.Current() != nil || svc.AddFiles([]string{file}) == nil {
		t.Fatal("share before start")
	}
	if err := svc.StartShare(nil, true, "phone-join"); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddFiles([]string{file}); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(svc.Current())
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"reach":"`, `"locked":false`, `"devices":[]`, `"name":"hello.txt"`, `"size":5`} {
		if !strings.Contains(string(payload), field) {
			t.Errorf("payload lacks %s", field)
		}
	}
	if err := svc.RemoveFile(svc.Current().Files[0].ID); err != nil {
		t.Fatal(err)
	}
	if n := len(svc.Current().Files); n != 0 {
		t.Fatalf("%d files after remove", n)
	}
	svc.StopShare()
	if svc.Current() != nil {
		t.Fatal("share after stop")
	}
}

func TestReceiveFromWindow(t *testing.T) {
	svc, file := newService(t)
	if err := svc.StartShare([]string{file}, true, "phone-join"); err != nil {
		t.Fatal(err)
	}
	sent := svc.Current()
	recv := &ReceiveService{paths: svc.paths}
	t.Cleanup(recv.Disconnect)
	if err := recv.Connect(sent.Address, sent.Words, sent.PIN); err != nil {
		t.Fatal(err)
	}
	view, err := recv.Wait(0)
	if err != nil {
		t.Fatal(err)
	}
	if name, err := recv.Save(view.List.Files[0], t.TempDir()); err != nil || name != "hello.txt" {
		t.Fatalf("saved %q, %v", name, err)
	}
	if view.HostFingerprint == "" || view.Host == "" {
		t.Fatalf("sender identity host=%q fp=%q", view.Host, view.HostFingerprint)
	}
}

func TestTunnelFailureDoesNotStartShare(t *testing.T) {
	svc, file := newService(t)
	svc.cfg.Providers.Cloudflare.Binary = filepath.Join(t.TempDir(), "missing-cloudflared")
	err := svc.StartShare([]string{file}, false, "token-handoff")
	if err == nil || svc.Current() != nil {
		t.Fatalf("started after tunnel failure: %v", err)
	}
	if !errors.Is(err, host.ErrTunnel) {
		t.Fatalf("got %v", err)
	}
}

func TestNgrokMissingDoesNotStartShare(t *testing.T) {
	svc, file := newService(t)
	svc.cfg.Provider = config.ProviderNgrok
	svc.cfg.Providers.Ngrok.Binary = filepath.Join(t.TempDir(), "missing-ngrok")
	err := svc.StartShare([]string{file}, false, "phone-join")
	if err == nil || svc.Current() != nil {
		t.Fatalf("started without ngrok: %v", err)
	}
	if !errors.Is(err, ngrok.ErrNotInstalled) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), "PATH") {
		t.Fatalf("got %v", err)
	}
}

func TestMissingFileIsAnError(t *testing.T) {
	svc, file := newService(t)
	if err := svc.StartShare([]string{file + ".gone"}, true, "phone-join"); err == nil {
		t.Fatal("missing file shared")
	}
}

func TestSettingsReadAndWriteConfigFile(t *testing.T) {
	svc, _ := newService(t)
	cfg := config.Default()
	cfg.Providers.Cloudflare.Mode = "named"
	cfg.Providers.Cloudflare.Hostname = "files.example.com"
	if err := svc.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	view, err := svc.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if view.File.Providers.Cloudflare.Mode != "named" || view.File.Providers.Cloudflare.Hostname != "files.example.com" {
		t.Fatalf("%+v", view.File.Providers.Cloudflare)
	}
	if !strings.HasSuffix(view.Path, "config.json") {
		t.Fatalf("path %s", view.Path)
	}
	data, err := os.ReadFile(svc.paths.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"mode": "named"`) {
		t.Fatalf("disk %s", data)
	}
}

func TestSettingsSkipsReachProbes(t *testing.T) {
	svc, _ := newService(t)
	start := time.Now()
	view, err := svc.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("Settings took %s", d)
	}
	if view.Reach != (ReachMap{}) {
		t.Fatalf("Settings probed: %+v", view.Reach)
	}
	if view.Cloudflared != (cloudflare.Account{}) {
		t.Fatalf("Settings listed tunnels: %+v", view.Cloudflared)
	}
}

func TestTestReachNgrokMissing(t *testing.T) {
	svc, _ := newService(t)
	cfg := config.Default()
	cfg.Providers.Ngrok.Binary = filepath.Join(t.TempDir(), "missing-ngrok")
	got := svc.TestReach(config.ProviderNgrok, cfg)
	if got.Ok || !strings.Contains(got.Detail, "PATH") {
		t.Fatalf("%+v", got)
	}
}

func TestTestReachLANMissingInterface(t *testing.T) {
	svc, _ := newService(t)
	cfg := config.Default()
	cfg.Network.Interface = "not-a-nic"
	got := svc.TestReach(config.ProviderP2P, cfg)
	if got.Ok || got.Detail == "" {
		t.Fatalf("%+v", got)
	}
}

func TestSaveSettingsRejectsNamedWithoutHostname(t *testing.T) {
	svc, _ := newService(t)
	cfg := config.Default()
	cfg.Providers.Cloudflare.Mode = "named"
	if err := svc.SaveSettings(cfg); err == nil {
		t.Fatal("saved named tunnel with no hostname")
	}
}

func TestNamedShareAsksToLogIn(t *testing.T) {
	svc, file := newService(t)
	svc.cfg.Providers.Cloudflare.Mode = "named"
	svc.cfg.Providers.Cloudflare.Hostname = "files.example.com"
	svc.cfg.Providers.Cloudflare.Binary = filepath.Join(t.TempDir(), "missing-cloudflared")
	err := svc.StartShare([]string{file}, false, "phone-join")
	if err == nil || svc.Current() != nil {
		t.Fatalf("started without cloudflared: %v", err)
	}
	if !strings.Contains(err.Error(), "not installed") && !strings.Contains(err.Error(), "not logged in") {
		t.Fatalf("got %v", err)
	}
}
