package wormhole

import (
	"crypto/tls"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	bcrypto "github.com/gsantiago/bulla/internal/crypto"
)

func TestEchoedClientTagFailsHandshake(t *testing.T) {
	helper := startTestHelper(t)
	hostID, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	guestID, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	secret := "abacus-bacon-circle-dagger-echo-falcon"
	psk := mustPSK(t, secret)
	errc := make(chan error, 1)
	go func() {
		conn, err := DialHelper(t.Context(), helper, mustToken(t, secret))
		if err != nil {
			errc <- err
			return
		}
		defer conn.Close()
		if err := echoShakeAndBind(conn, hostID); err != nil {
			errc <- err
			return
		}
		errc <- nil
	}()
	_, _, err = Dial(t.Context(), helper, secret, guestID)
	if err == nil {
		t.Fatal("accepted a server that echoed the client tag")
	}
	if !strings.Contains(err.Error(), "echo") && !strings.Contains(err.Error(), "mismatch") && !strings.Contains(err.Error(), "psk") && !strings.Contains(err.Error(), "slot") {
		t.Fatalf("wrong error: %v", err)
	}
	_ = psk
	select {
	case <-errc:
	case <-time.After(2 * time.Second):
	}
}

func echoShakeAndBind(conn net.Conn, identity *bcrypto.Identity) error {
	clientTag := make([]byte, 48)
	if _, err := io.ReadFull(conn, clientTag); err != nil {
		return err
	}
	if _, err := conn.Write(clientTag); err != nil {
		return err
	}
	cfg := bcrypto.P2PTLSConfig(identity.Cert)
	cfg.NextProtos = []string{alpn}
	tlsConn := tls.Server(conn, cfg)
	if err := tlsConn.Handshake(); err != nil {
		return err
	}
	tag := make([]byte, 48)
	if _, err := io.ReadFull(tlsConn, tag); err != nil {
		return err
	}
	_, err := tlsConn.Write(tag)
	return err
}

func TestHonestHandshakePinsSender(t *testing.T) {
	helper := startTestHelper(t)
	hostID, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	guestID, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	secret := "abacus-bacon-circle-dagger-echo-falcon"
	ctx := t.Context()
	go func() {
		conn, err := DialHelper(ctx, helper, mustToken(t, secret))
		if err != nil {
			return
		}
		if err := Shake(conn, mustPSK(t, secret), false); err != nil {
			conn.Close()
			return
		}
		tlsConn, err := Handshake(conn, hostID, mustPSK(t, secret), false, "")
		if err != nil {
			conn.Close()
			return
		}
		tlsConn.Close()
	}()
	conn, err := DialHelper(ctx, helper, mustToken(t, secret))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := Shake(conn, mustPSK(t, secret), true); err != nil {
		t.Fatal(err)
	}
	want := bcrypto.PublicFingerprint(hostID.Private.PublicKey())
	tlsConn, err := Handshake(conn, guestID, mustPSK(t, secret), true, want)
	if err != nil {
		t.Fatal(err)
	}
	defer tlsConn.Close()
	if err := bcrypto.MatchFingerprint(tlsConn.ConnectionState(), want); err != nil {
		t.Fatal(err)
	}
	wrong := bcrypto.PublicFingerprint(guestID.Private.PublicKey())
	if err := bcrypto.MatchFingerprint(tlsConn.ConnectionState(), wrong); err == nil {
		t.Fatal("accepted the wrong identity")
	}
}

func TestWrongFingerprintFailsHandshake(t *testing.T) {
	helper := startTestHelper(t)
	hostID, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	guestID, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	secret := "abacus-bacon-circle-dagger-echo-falcon"
	ctx := t.Context()
	go func() {
		conn, err := DialHelper(ctx, helper, mustToken(t, secret))
		if err != nil {
			return
		}
		if err := Shake(conn, mustPSK(t, secret), false); err != nil {
			conn.Close()
			return
		}
		tlsConn, err := Handshake(conn, hostID, mustPSK(t, secret), false, "")
		if err != nil {
			conn.Close()
			return
		}
		tlsConn.Close()
	}()
	conn, err := DialHelper(ctx, helper, mustToken(t, secret))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := Shake(conn, mustPSK(t, secret), true); err != nil {
		t.Fatal(err)
	}
	wrong := bcrypto.PublicFingerprint(guestID.Private.PublicKey())
	_, err = Handshake(conn, guestID, mustPSK(t, secret), true, wrong)
	if err == nil {
		t.Fatal("accepted the wrong identity")
	}
}
