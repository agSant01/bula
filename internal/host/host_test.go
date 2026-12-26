package host

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gsantiago/bula/internal/auth"
	"github.com/gsantiago/bula/internal/config"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
)

func TestMain(m *testing.M) {
	bcrypto.UseFakeWrap()
	os.Exit(m.Run())
}

func TestWormholeShareHasNoPhoneQR(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	cfg.Provider = config.ProviderWormhole
	session, err := Start(context.Background(), Options{
		Paths: config.Paths{
			Config:  filepath.Join(root, "config"),
			Data:    filepath.Join(root, "data"),
			State:   filepath.Join(root, "state"),
			Cache:   filepath.Join(root, "cache"),
			Runtime: filepath.Join(root, "runtime"),
		},
		Config: cfg,
		Mode:   auth.PhoneJoin,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Stop()
	if session.Reach != ReachWormhole {
		t.Fatalf("reach %q", session.Reach)
	}
	if session.QRSVG != "" || session.Link != "" {
		t.Fatalf("phone QR/link %q %q", session.QRSVG, session.Link)
	}
	if session.Words == "" {
		t.Fatal("missing words")
	}
}

func TestEmptyLocalShareServesThePage(t *testing.T) {
	root := t.TempDir()
	session, err := Start(context.Background(), Options{
		Paths: config.Paths{
			Config:  filepath.Join(root, "config"),
			Data:    filepath.Join(root, "data"),
			State:   filepath.Join(root, "state"),
			Cache:   filepath.Join(root, "cache"),
			Runtime: filepath.Join(root, "runtime"),
		},
		Config:    config.Default(),
		LocalOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Stop()

	address, err := url.Parse(session.Address)
	if err != nil {
		t.Fatal(err)
	}
	if want := originIP(true, config.Network{}); address.Hostname() != want {
		t.Fatalf("address host %s, want %s", address.Hostname(), want)
	}
	if session.Link != session.Address+"/#"+session.Words || !strings.Contains(session.QRSVG, "<svg") {
		t.Fatalf("link %s", session.Link)
	}
	if len(session.State().Files) != 0 || len(session.State().PIN) != 6 {
		t.Fatalf("state %+v", session.State())
	}

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: bcrypto.LANClientTLSConfig()}}
	for path, want := range map[string]string{
		"/":                  "unlock-form",
		"/shared/receive.js": "deriveKeys",
		"/words.txt":         "abacus",
	} {
		resp, err := client.Get(session.Address + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(body), want) {
			t.Errorf("%s lacks %s", path, want)
		}
		if path == "/" && !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("missing csp on %s: %q", path, resp.Header.Get("Content-Security-Policy"))
		}
	}
	resp, err := client.Get(session.Address + "/connection")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), `"cnsa"`) {
		t.Fatalf("connection %s", body)
	}
}
