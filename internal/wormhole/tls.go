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
)

// Handshake runs Bula hybrid TLS on the spliced TCP, then binds it to the
// share PSK. Go has no external TLS-PSK API, so the PSK is an HMAC of the
// TLS 1.3 exporter. A splice racer without the words fails here.
func Handshake(conn net.Conn, identity *bcrypto.Identity, psk []byte, client bool) (*tls.Conn, error) {
	cfg := bcrypto.P2PTLSConfig(identity.Cert)
	cfg.NextProtos = []string{alpn}
	cfg.ServerName = "bulla.local"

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
	mac := hmac.New(sha512.New384, psk)
	mac.Write(ekm)
	tag := mac.Sum(nil)

	peer := make([]byte, len(tag))
	if client {
		if _, err := conn.Write(tag); err != nil {
			return err
		}
		if _, err := io.ReadFull(conn, peer); err != nil {
			return err
		}
	} else {
		if _, err := io.ReadFull(conn, peer); err != nil {
			return err
		}
		if _, err := conn.Write(tag); err != nil {
			return err
		}
	}
	if subtle.ConstantTimeCompare(tag, peer) != 1 {
		return fmt.Errorf("wormhole tls psk mismatch")
	}
	return nil
}
