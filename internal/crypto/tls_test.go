package crypto

import (
	"crypto/tls"
	"errors"
	"net"
	"testing"
)

func TestP2PRejectsClassicalCurves(t *testing.T) {
	for _, id := range []tls.CurveID{tls.X25519, tls.CurveP256, tls.X25519MLKEM768, tls.SecP384r1MLKEM1024} {
		if AllowedP2PCurve(id) {
			t.Fatalf("p2p allowed %s", id)
		}
	}
	if !AllowedP2PCurve(tls.MLKEM1024) {
		t.Fatal("p2p rejected MLKEM1024")
	}
}

func TestBrowserAllowsHybridOnly(t *testing.T) {
	if AllowedBrowserCurve(tls.X25519) || AllowedBrowserCurve(tls.CurveP256) || AllowedBrowserCurve(tls.CurveP384) {
		t.Fatal("browser allowed a classical group")
	}
	if !AllowedBrowserCurve(tls.X25519MLKEM768) {
		t.Fatal("browser rejected X25519MLKEM768 hybrid")
	}
}

func TestVerifyRejectsAES128(t *testing.T) {
	err := verifyProfile(ProfileBrowser)(tls.ConnectionState{
		Version:     tls.VersionTLS13,
		CipherSuite: tls.TLS_AES_128_GCM_SHA256,
		CurveID:     tls.X25519MLKEM768,
	})
	if err == nil {
		t.Fatal("accepted AES-128")
	}
}

func TestVerifyRejectsTLS12(t *testing.T) {
	err := verifyProfile(ProfileP2P)(tls.ConnectionState{
		Version:     tls.VersionTLS12,
		CipherSuite: tls.TLS_AES_256_GCM_SHA384,
		CurveID:     tls.MLKEM1024,
	})
	if err == nil {
		t.Fatal("accepted TLS 1.2")
	}
}

func TestClientOffersOnlyAES256(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	go func() { _ = tls.Client(client, LANClientTLSConfig()).Handshake() }()
	var offered []uint16
	_ = tls.Server(server, &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		offered = hello.CipherSuites
		return nil, errors.New("seen enough")
	}}).Handshake()
	if len(offered) != 1 || offered[0] != tls.TLS_AES_256_GCM_SHA384 {
		t.Fatalf("offered %x", offered)
	}
}
