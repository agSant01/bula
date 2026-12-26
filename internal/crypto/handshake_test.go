package crypto

import (
	"crypto/tls"
	"net"
	"testing"
	"time"
)

func TestBrowserHandshakeRejectsTLS12(t *testing.T) {
	dir := t.TempDir()
	cert, err := LoadOrCreateBrowserCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = tls.Server(conn, BrowserTLSConfig(cert)).Handshake()
	}()

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := tls.Client(conn, &tls.Config{
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS12,
		MaxVersion:         tls.VersionTLS12,
	})
	if err := client.Handshake(); err == nil {
		t.Fatal("accepted TLS 1.2")
	}
}

func TestBrowserHandshakeTLS13(t *testing.T) {
	dir := t.TempDir()
	cert, err := LoadOrCreateBrowserCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		srv := tls.Server(conn, BrowserTLSConfig(cert))
		_ = srv.Handshake()
	}()

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := tls.Client(conn, LANClientTLSConfig())
	if err := client.Handshake(); err != nil {
		t.Fatal(err)
	}
	cs := client.ConnectionState()
	if cs.Version != tls.VersionTLS13 {
		t.Fatalf("version %d", cs.Version)
	}
	if cs.CipherSuite != tls.TLS_AES_256_GCM_SHA384 {
		t.Fatalf("suite %s", tls.CipherSuiteName(cs.CipherSuite))
	}
	if !AllowedBrowserCurve(cs.CurveID) {
		t.Fatalf("curve %s", cs.CurveID)
	}
}
