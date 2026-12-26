package wormhole

import (
	"crypto/hmac"
	"crypto/sha512"
	"crypto/subtle"
	"crypto/tls"
	"fmt"
	"io"
	"net"

	bcrypto "github.com/gsantiago/bulla/internal/crypto"
)

const (
	alpn          = "h2"
	exporterLabel = "EXPORTER-bula-tls-bind"
	bindClient    = "client"
	bindServer    = "server"
)

// Handshake runs Bula hybrid TLS on the spliced TCP, then binds it to the
// share PSK with domain-separated client and server tags. An echo of the
// client tag fails. fingerprint pins the sender ML-DSA identity when known.
func Handshake(conn net.Conn, identity *bcrypto.Identity, psk []byte, client bool, fingerprint string) (*tls.Conn, error) {
	cfg := bcrypto.P2PTLSConfig(identity.TLSCertificates()...)
	cfg.NextProtos = []string{alpn}
	cfg.ServerName = "bulla.local"
	if client && fingerprint != "" {
		cfg.VerifyPeerCertificate = bcrypto.PinFingerprints(fingerprint)
	}

	var tlsConn *tls.Conn
	if client {
		tlsConn = tls.Client(conn, cfg)
	} else {
		tlsConn = tls.Server(conn, cfg)
	}
	if err := tlsConn.Handshake(); err != nil {
		return nil, fmt.Errorf("bula tls: %w", err)
	}
	if err := bindPSK(tlsConn, psk, client); err != nil {
		tlsConn.Close()
		return nil, err
	}
	return tlsConn, nil
}

func bindPSK(conn *tls.Conn, psk []byte, client bool) error {
	state := conn.ConnectionState()
	ekm, err := (&state).ExportKeyingMaterial(exporterLabel, nil, pskSize)
	if err != nil {
		return fmt.Errorf("tls exporter: %w", err)
	}
	localRole, peerRole := bindServer, bindClient
	if client {
		localRole, peerRole = bindClient, bindServer
	}
	local := bindTag(psk, ekm, localRole)
	expect := bindTag(psk, ekm, peerRole)
	peer, err := exchange(conn, local, client)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(local, peer) == 1 {
		return fmt.Errorf("wormhole tls psk echo")
	}
	if subtle.ConstantTimeCompare(expect, peer) != 1 {
		return fmt.Errorf("wormhole tls psk mismatch")
	}
	return nil
}

func bindTag(psk, ekm []byte, role string) []byte {
	mac := hmac.New(sha512.New384, psk)
	mac.Write(ekm)
	mac.Write([]byte(role))
	return mac.Sum(nil)
}

func exchange(conn io.ReadWriter, local []byte, client bool) ([]byte, error) {
	peer := make([]byte, len(local))
	if client {
		if _, err := conn.Write(local); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(conn, peer); err != nil {
			return nil, err
		}
		return peer, nil
	}
	if _, err := io.ReadFull(conn, peer); err != nil {
		return nil, err
	}
	if _, err := conn.Write(local); err != nil {
		return nil, err
	}
	return peer, nil
}
