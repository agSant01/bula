package wormhole

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	bcrypto "github.com/gsantiago/bulla/internal/crypto"
)

func TestHTTPMuxOnOneSplice(t *testing.T) {
	helper := startTestHelper(t)
	secret := "abacus-bacon-circle-dagger-echo-falcon"
	hostID, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	guestID, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	slowStarted := make(chan struct{})
	releaseSlow := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/slow":
			close(slowStarted)
			<-releaseSlow
			_, _ = io.WriteString(w, "slow")
		case "/fast":
			_, _ = io.WriteString(w, "fast")
		default:
			http.NotFound(w, r)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	errc := make(chan error, 1)
	go func() {
		conn, err := DialHelper(ctx, helper, mustToken(t, secret))
		if err != nil {
			errc <- err
			return
		}
		if err := Shake(conn, mustPSK(t, secret), false); err != nil {
			errc <- err
			return
		}
		tlsConn, err := Handshake(conn, hostID, mustPSK(t, secret), false, "")
		if err != nil {
			errc <- err
			return
		}
		ServeOrigin(ctx, tlsConn, handler)
		errc <- nil
	}()

	tlsConn, rt, err := Dial(ctx, helper, secret, guestID)
	if err != nil {
		t.Fatal(err)
	}
	defer tlsConn.Close()
	client := &http.Client{Transport: rt}

	slowBody := make(chan string, 1)
	go func() {
		resp, err := client.Get(ClientBase() + "/slow")
		if err != nil {
			slowBody <- err.Error()
			return
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		slowBody <- string(b)
	}()

	select {
	case <-slowStarted:
	case <-ctx.Done():
		t.Fatal("slow request never started")
	}

	resp, err := client.Get(ClientBase() + "/fast")
	if err != nil {
		t.Fatal(err)
	}
	fast, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(fast) != "fast" {
		t.Fatalf("fast %q", fast)
	}
	close(releaseSlow)
	if got := <-slowBody; got != "slow" {
		t.Fatalf("slow %q", got)
	}
	cancel()
	select {
	case <-errc:
	case <-time.After(2 * time.Second):
	}
}

func TestWrongPSKFailsHandshake(t *testing.T) {
	helper := startTestHelper(t)
	hostID, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	guestID, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	go func() {
		conn, err := DialHelper(ctx, helper, mustToken(t, "abacus-bacon-circle-dagger-echo-falcon"))
		if err != nil {
			return
		}
		if err := Shake(conn, mustPSK(t, "abacus-bacon-circle-dagger-echo-falcon"), false); err != nil {
			conn.Close()
			return
		}
		tlsConn, err := Handshake(conn, hostID, mustPSK(t, "abacus-bacon-circle-dagger-echo-falcon"), false, "")
		if err != nil {
			conn.Close()
			return
		}
		tlsConn.Close()
	}()
	_, _, err = Dial(ctx, helper, "circle-dagger-echo-falcon-garden-hat", guestID)
	if err == nil {
		t.Fatal("accepted a different share secret")
	}
}

func mustToken(t *testing.T, secret string) []byte {
	t.Helper()
	token, err := RelayToken(secret)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func mustPSK(t *testing.T, secret string) []byte {
	t.Helper()
	psk, err := TLSPSK(secret)
	if err != nil {
		t.Fatal(err)
	}
	return psk
}

// startTestHelper is a tiny please-relay splice: two sides, same token, then copy.
func startTestHelper(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	var mu sync.Mutex
	type pending struct {
		conn net.Conn
		side string
	}
	waiting := map[string]pending{}
	spliced := map[string]struct{}{}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				line, err := readLine(conn)
				if err != nil {
					conn.Close()
					return
				}
				token, side, ok := parsePlease(line)
				if !ok {
					conn.Close()
					return
				}
				mu.Lock()
				if _, live := spliced[token]; live {
					mu.Unlock()
					_, _ = io.WriteString(conn, "busy\n")
					conn.Close()
					return
				}
				peer, found := waiting[token]
				if !found {
					waiting[token] = pending{conn, side}
					mu.Unlock()
					return
				}
				delete(waiting, token)
				spliced[token] = struct{}{}
				mu.Unlock()
				if peer.side == side {
					conn.Close()
					peer.conn.Close()
					return
				}
				_, _ = io.WriteString(conn, "ok\n")
				_, _ = io.WriteString(peer.conn, "ok\n")
				go func() { _, _ = io.Copy(conn, peer.conn); conn.Close(); peer.conn.Close() }()
				_, _ = io.Copy(peer.conn, conn)
				conn.Close()
				peer.conn.Close()
				mu.Lock()
				delete(spliced, token)
				mu.Unlock()
			}()
		}
	}()
	return ln.Addr().String()
}

func parsePlease(line string) (token, side string, ok bool) {
	const prefix = "please relay "
	const mid = " for side "
	line = strings.TrimRight(line, "\r\n")
	rest, found := strings.CutPrefix(line, prefix)
	if !found {
		return "", "", false
	}
	token, side, ok = strings.Cut(rest, mid)
	return token, side, ok
}
