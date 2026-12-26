package wormhole

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func TestHelperWaitTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(io.Discard, conn)
			}()
		}
	}()

	prev := handshakeWait
	handshakeWait = 50 * time.Millisecond
	t.Cleanup(func() { handshakeWait = prev })

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err = DialHelper(ctx, ln.Addr().String(), make([]byte, tokenSize))
	if !errors.Is(err, ErrHelperWait) {
		t.Fatalf("got %v", err)
	}
}

func TestThirdPeerGetsOnePeerError(t *testing.T) {
	helper := startTestHelper(t)
	token := make([]byte, tokenSize)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	type dialed struct {
		conn net.Conn
		err  error
	}
	first := make(chan dialed, 1)
	go func() {
		c, err := DialHelper(ctx, helper, token)
		first <- dialed{c, err}
	}()
	b, err := DialHelper(ctx, helper, token)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	a := <-first
	if a.err != nil {
		t.Fatal(a.err)
	}
	defer a.conn.Close()

	_, err = DialHelper(ctx, helper, token)
	if !errors.Is(err, ErrOnePeer) {
		t.Fatalf("got %v", err)
	}
}

func TestProbeHelperClosedPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := Probe(ctx, addr); err == nil {
		t.Fatal("probe of a closed port succeeded")
	}
}

func TestProbeHelperAccepts(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := Probe(ctx, ln.Addr().String()); err != nil {
		t.Fatal(err)
	}
}
