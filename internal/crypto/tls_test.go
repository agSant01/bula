package crypto

import (
	"crypto/tls"
	"errors"
	"net"
	"strings"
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

func TestDescribeBrowserIsNotCNSA(t *testing.T) {
	info := Describe(tls.ConnectionState{
		Version:     tls.VersionTLS13,
		CipherSuite: tls.TLS_AES_256_GCM_SHA384,
		CurveID:     tls.X25519MLKEM768,
	}, ProfileBrowser)
	if info.CNSA {
		t.Fatal("browser hybrid must not be CNSA")
	}
	if !info.PQC {
		t.Fatal("hybrid ML-KEM must count as PQC")
	}
	if info.PreferredTaken {
		t.Fatal("X25519MLKEM768 is not the preferred group")
	}
	if info.Note == "" {
		t.Fatal("should say the client did not take the preferred group")
	}
	if !info.KEXPQC || info.KEXCNSA {
		t.Fatalf("hybrid kex pqc=%v cnsa=%v", info.KEXPQC, info.KEXCNSA)
	}
	if info.CertPQC || info.CertCNSA {
		t.Fatal("browser describe without a cert must not mark the certificate PQC")
	}
}

func TestDescribeSplitsKeyExchangeAndCertificate(t *testing.T) {
	browser := Describe(tls.ConnectionState{
		Version:     tls.VersionTLS13,
		CipherSuite: tls.TLS_AES_256_GCM_SHA384,
		CurveID:     tls.X25519MLKEM768,
	}, ProfileBrowser)
	browser.CertAlgo = "P-384 ECDSA"
	browser = browser.withSecurity()
	if !browser.KEXPQC || browser.CertPQC {
		t.Fatalf("browser kexPqc=%v certPqc=%v", browser.KEXPQC, browser.CertPQC)
	}
	if browser.KEXCNSA || browser.CertCNSA || browser.CNSA {
		t.Fatal("browser hybrid must not be CNSA 2.0")
	}

	native := Describe(tls.ConnectionState{
		Version:     tls.VersionTLS13,
		CipherSuite: tls.TLS_AES_256_GCM_SHA384,
		CurveID:     tls.MLKEM1024,
	}, ProfileP2P)
	native.CertAlgo = "ML-DSA-87"
	native = native.withSecurity()
	if !native.KEXPQC || !native.KEXCNSA || !native.CertPQC || !native.CertCNSA {
		t.Fatalf("native flags %+v", native)
	}
}

func TestFormatConnectionKeepsSectionsApart(t *testing.T) {
	info := Describe(tls.ConnectionState{
		Version:     tls.VersionTLS13,
		CipherSuite: tls.TLS_AES_256_GCM_SHA384,
		CurveID:     tls.X25519MLKEM768,
	}, ProfileBrowser)
	info.CertAlgo = "P-384 ECDSA"
	info.CertCN = "bulla-browser"
	info = info.withSecurity()
	text := FormatConnection(info)
	for _, want := range []string{"Key exchange", "Certificate", "PQC Secure", "PQ signature", "browser-hybrid", "X25519MLKEM768"} {
		if !strings.Contains(text, want) {
			t.Fatalf("format missing %q in\n%s", want, text)
		}
	}
	kex := strings.Index(text, "Key exchange")
	cert := strings.Index(text, "Certificate")
	if kex < 0 || cert < 0 || kex > cert {
		t.Fatalf("sections out of order:\n%s", text)
	}
}

func TestMarkQUICInitialClearsCNSA(t *testing.T) {
	info := Describe(tls.ConnectionState{
		Version:     tls.VersionTLS13,
		CipherSuite: tls.TLS_AES_256_GCM_SHA384,
		CurveID:     tls.MLKEM1024,
	}, ProfileP2P).MarkQUICInitial()
	if info.CNSA {
		t.Fatal("QUIC Initial must not be claimed CNSA")
	}
	if !info.QUICInitialAES128 {
		t.Fatal("missing QUIC Initial flag")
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
