package wormhole

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const (
	slotClient = "bula-slot-client"
	slotServer = "bula-slot-server"
)

const handshakeLimit = 256

// handshakeWait caps how long we sit on the helper waiting for ok, even if
// the share context has no deadline.
var handshakeWait = 45 * time.Second

// PleaseRelay is the current transit-relay first line. Skip Wormhole's
// sender|receiver ready/go; Bula TLS starts right after ok.
func PleaseRelay(token, side []byte) string {
	return fmt.Sprintf("please relay %x for side %x\n", token, side)
}

// HelperAddr turns tcp:host:port or host:port into a dial address.
func HelperAddr(helper string) (string, error) {
	helper = strings.TrimSpace(helper)
	if helper == "" {
		helper = DefaultHelper
	}
	helper = strings.TrimPrefix(helper, "tcp:")
	host, port, err := net.SplitHostPort(helper)
	if err != nil {
		return "", fmt.Errorf("wormhole helper %q must look like tcp:host:port", helper)
	}
	if host == "" || port == "" {
		return "", fmt.Errorf("wormhole helper %q must look like tcp:host:port", helper)
	}
	return net.JoinHostPort(host, port), nil
}

// Probe reports whether the transit helper answers TCP, without waiting for
// another Bula or starting a share.
func Probe(ctx context.Context, helper string) error {
	addr, err := HelperAddr(helper)
	if err != nil {
		return err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return errors.New("the Magic Wormhole helper is not reachable")
	}
	_ = conn.Close()
	return nil
}

func newSide() ([]byte, error) {
	side := make([]byte, sideSize)
	if _, err := rand.Read(side); err != nil {
		return nil, err
	}
	return side, nil
}

// DialHelper TCP-connects to the volunteer or configured helper, sends the
// please-relay line, and waits for ok. The returned conn is still plaintext.
func DialHelper(ctx context.Context, helper string, token []byte) (net.Conn, error) {
	addr, err := HelperAddr(helper)
	if err != nil {
		return nil, err
	}
	side, err := newSide()
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("wormhole helper is not reachable")
	}
	if err := handshake(ctx, conn, token, side); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// Shake is a directional check on the plaintext splice after ok. Client and
// server tags differ; echoing the client tag fails. The volunteer helper is
// not an authenticated hop.
func Shake(conn net.Conn, psk []byte, client bool) error {
	localLabel, peerLabel := slotServer, slotClient
	if client {
		localLabel, peerLabel = slotClient, slotServer
	}
	local := slotTag(psk, localLabel)
	expect := slotTag(psk, peerLabel)
	peer, err := exchange(conn, local, client)
	if err != nil {
		return fmt.Errorf("wormhole slot: %w", err)
	}
	if subtle.ConstantTimeCompare(local, peer) == 1 {
		return fmt.Errorf("wormhole slot echo")
	}
	if subtle.ConstantTimeCompare(expect, peer) != 1 {
		return fmt.Errorf("wormhole slot mismatch")
	}
	return nil
}

func slotTag(psk []byte, label string) []byte {
	mac := hmac.New(sha512.New384, psk)
	mac.Write([]byte(label))
	return mac.Sum(nil)
}

func handshake(ctx context.Context, conn net.Conn, token, side []byte) error {
	wait := time.Now().Add(handshakeWait)
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(wait) {
		wait = deadline
	}
	_ = conn.SetDeadline(wait)
	if _, err := io.WriteString(conn, PleaseRelay(token, side)); err != nil {
		return fmt.Errorf("wormhole helper write: %w", err)
	}
	line, err := readLine(conn)
	_ = conn.SetDeadline(time.Time{})
	if err != nil {
		return handshakeReadErr(err)
	}
	switch strings.TrimSpace(line) {
	case "ok":
		return nil
	case "busy":
		return ErrOnePeer
	default:
		return fmt.Errorf("wormhole helper refused: %s", strings.TrimSpace(line))
	}
}

func handshakeReadErr(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrOnePeer
	}
	var nerr net.Error
	if errors.As(err, &nerr) && nerr.Timeout() {
		return ErrHelperWait
	}
	return fmt.Errorf("wormhole helper: %w", err)
}

// readLine reads one newline-terminated line without buffering past it, so
// the following Bula TLS bytes stay on the conn.
func readLine(r io.Reader) (string, error) {
	var b []byte
	buf := make([]byte, 1)
	for len(b) < handshakeLimit {
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		b = append(b, buf[0])
		if buf[0] == '\n' {
			return string(b), nil
		}
	}
	return "", fmt.Errorf("wormhole helper handshake line is too long")
}
