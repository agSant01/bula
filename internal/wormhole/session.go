package wormhole

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"time"

	bcrypto "github.com/gsantiago/bulla/internal/crypto"
)

const dummyHost = "bula.wormhole"

// Host waits LANWait for a LAN peer, then occupies the helper until ctx ends.
// One transit token is one pair; a new helper dial starts after the splice drops.
func Host(ctx context.Context, helper, secret string, identity *bcrypto.Identity, handler http.Handler, lanPeer func() bool) error {
	if waitLAN(ctx, lanPeer) {
		return nil
	}
	token, psk, err := secrets(secret)
	if err != nil {
		return err
	}
	if helper == "" {
		helper = DefaultHelper
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := serveOnce(ctx, helper, token, psk, identity, handler); err != nil && ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

func waitLAN(ctx context.Context, lanPeer func() bool) bool {
	if lanPeer == nil {
		return false
	}
	deadline := time.Now().Add(LANWait)
	for time.Now().Before(deadline) {
		if lanPeer() {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(50 * time.Millisecond):
		}
	}
	return lanPeer()
}

func serveOnce(ctx context.Context, helper string, token, psk []byte, identity *bcrypto.Identity, handler http.Handler) error {
	conn, err := DialHelper(ctx, helper, token)
	if err != nil {
		return err
	}
	if err := Shake(conn, psk, false); err != nil {
		conn.Close()
		return err
	}
	tlsConn, err := Handshake(conn, identity, psk, false, "")
	if err != nil {
		conn.Close()
		return err
	}
	defer tlsConn.Close()
	ServeOrigin(ctx, tlsConn, handler)
	return nil
}

// Dial is the receiving Bula: helper, Bula TLS with PSK, HTTP/2 client.
func Dial(ctx context.Context, helper, secret string, identity *bcrypto.Identity) (*tls.Conn, http.RoundTripper, error) {
	token, psk, err := secrets(secret)
	if err != nil {
		return nil, nil, err
	}
	conn, err := DialHelper(ctx, helper, token)
	if err != nil {
		return nil, nil, err
	}
	if err := Shake(conn, psk, true); err != nil {
		conn.Close()
		return nil, nil, err
	}
	tlsConn, err := Handshake(conn, identity, psk, true, "")
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	rt, err := ClientTransport(tlsConn)
	if err != nil {
		tlsConn.Close()
		return nil, nil, err
	}
	return tlsConn, rt, nil
}

// ClientBase is the dummy origin URL used on the splice. There is no public
// Wormhole address; phones cannot open this.
func ClientBase() string {
	return "https://" + dummyHost
}

func secrets(secret string) (token, psk []byte, err error) {
	if secret == "" {
		return nil, nil, fmt.Errorf("wormhole share secret is empty")
	}
	token, err = RelayToken(secret)
	if err != nil {
		return nil, nil, err
	}
	psk, err = TLSPSK(secret)
	if err != nil {
		return nil, nil, err
	}
	return token, psk, nil
}
