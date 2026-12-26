package cloudflare

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheckHostname(t *testing.T) {
	for _, tt := range []struct {
		host, zone string
		want       string
	}{
		{"files.example.com", "example.com", ""},
		{"example.com", "example.com", ""},
		{"SHARE.example.com", "example.com", ""},
		{"share.gsntiago.me", "gsantiago.me", "share.gsntiago.me.gsantiago.me"},
		{"dev.api.example.com", "example.com", "nested under example.com"},
		{"dev.api.example.com", "", "is nested"},
		{"share", "example.com", "not a full hostname"},
		{"not a host", "", "not a valid hostname"},
		{"127.0.0.1", "example.com", "IP address"},
		{"https://files.example.com/", "example.com", ""},
	} {
		err := CheckHostname(tt.host, tt.zone)
		if tt.want == "" {
			if err != nil {
				t.Errorf("%q zone %q: %v", tt.host, tt.zone, err)
			}
			continue
		}
		if err == nil || !errors.Is(err, ErrHostname) || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q zone %q: got %v, want %s", tt.host, tt.zone, err, tt.want)
		}
	}
}

func TestLiveHostname(t *testing.T) {
	if got := liveHostname("share.gsntiago.me", "gsantiago.me"); got != "share.gsntiago.me.gsantiago.me" {
		t.Fatalf("got %s", got)
	}
	if got := liveHostname("share.gsantiago.me", "gsantiago.me"); got != "share.gsantiago.me" {
		t.Fatalf("got %s", got)
	}
	if got := liveHostname("share", "gsantiago.me"); got != "share.gsantiago.me" {
		t.Fatalf("got %s", got)
	}
}

func TestRoutedMismatch(t *testing.T) {
	out := "2023-03-01T19:04:05Z INF Added CNAME share.gsntiago.me.gsantiago.me which will route to this tunnel tunnelID=abc"
	err := routedMismatch("share.gsntiago.me", out)
	if err == nil || !strings.Contains(err.Error(), "share.gsntiago.me.gsantiago.me") {
		t.Fatalf("got %v", err)
	}
	if err := routedMismatch("share.gsntiago.me.gsantiago.me", out); err != nil {
		t.Fatal(err)
	}
	if err := routedMismatch("files.example.com", "routed"); err != nil {
		t.Fatal(err)
	}
}

func TestZoneFromPEMCertificate(t *testing.T) {
	block := pem.Block{Type: "CERTIFICATE", Bytes: testOriginCert(t, "gsantiago.me")}
	zone, zoneID, token := zoneFromPEM(pem.EncodeToMemory(&block))
	if zone != "gsantiago.me" || zoneID != "" || token != "" {
		t.Fatalf("zone %q id %q token empty=%v", zone, zoneID, token == "")
	}
}

func TestZoneFromPEMTokenLooksUpName(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cert.pem")
	body := pem.EncodeToMemory(&pem.Block{
		Type:  "ARGO TUNNEL TOKEN",
		Bytes: []byte(`{"zoneID":"zone1","accountID":"acct","apiToken":"secret"}`),
	})
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := zoneFromOriginCert(path, func(zoneID, token string) (string, error) {
		if zoneID != "zone1" || token != "secret" {
			t.Fatalf("lookup %s %s", zoneID, token)
		}
		return "gsantiago.me", nil
	})
	if err != nil || got != "gsantiago.me" {
		t.Fatalf("got %q %v", got, err)
	}
}

func TestZoneFromOriginCertMissing(t *testing.T) {
	_, err := zoneFromOriginCert(filepath.Join(t.TempDir(), "missing.pem"), nil)
	if err == nil || strings.Contains(err.Error(), "missing.pem") {
		t.Fatalf("got %v", err)
	}
}

func testOriginCert(t *testing.T, zone string) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: zone},
		DNSNames:     []string{"*." + zone, zone},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}
