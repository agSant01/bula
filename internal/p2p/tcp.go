package p2p

import (
	"context"
	"crypto/tls"
	"errors"
	"net"

	bcrypto "github.com/gsantiago/bula/internal/crypto"
)

// DialTLS opens TLS 1.3 over TCP to the sender, pinning the ML-DSA fingerprint.
// This is the CNSA path: there is no QUIC Initial.
func DialTLS(ctx context.Context, peer Peer, identity *bcrypto.Identity) (*tls.Conn, error) {
	if len(peer.TCP) == 0 {
		return nil, errors.New("no TLS addresses")
	}
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	type result struct {
		conn *tls.Conn
		err  error
	}
	results := make(chan result)
	won := make(chan struct{})
	defer close(won)
	for _, addr := range peer.TCP {
		go func() {
			conn, err := dialTLSAddr(ctx, addr, peer.Pins(), identity)
			select {
			case results <- result{conn, err}:
			case <-won:
				if conn != nil {
					conn.Close()
				}
			}
		}()
	}
	last := errors.New("no TLS addresses")
	for range peer.TCP {
		r := <-results
		if r.err == nil {
			return r.conn, nil
		}
		last = r.err
	}
	return nil, last
}

func dialTLSAddr(ctx context.Context, addr string, fingerprints []string, identity *bcrypto.Identity) (*tls.Conn, error) {
	cfg := ClientTLS(identity, fingerprints...).Clone()
	cfg.NextProtos = []string{ALPN, LegacyALPN, "h2"}
	d := &tls.Dialer{NetDialer: &net.Dialer{}, Config: cfg}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		conn.Close()
		return nil, errors.New("tls dial did not return tls.Conn")
	}
	return tlsConn, nil
}
