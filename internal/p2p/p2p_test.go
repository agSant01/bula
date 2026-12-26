package p2p

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/gsantiago/bulla/internal/auth"
	bcrypto "github.com/gsantiago/bulla/internal/crypto"
	"github.com/gsantiago/bulla/internal/share"
)

func newIdentity(t *testing.T) *bcrypto.Identity {
	t.Helper()
	id, err := bcrypto.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDialNeedsSessionAndIdentity(t *testing.T) {
	guard, err := auth.NewGuard(auth.PhoneJoin)
	if err != nil {
		t.Fatal(err)
	}
	host, guest := newIdentity(t), newIdentity(t)
	srv, err := Listen(share.NewCatalog(""), guard, host, "", share.NewChat(), "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	go func() { _ = srv.Serve(ctx) }()
	_, port, _ := net.SplitHostPort(srv.Addr().String())
	peer := Peer{
		Addrs:       []string{"127.0.0.1:" + port},
		Fingerprint: bcrypto.PublicFingerprint(host.Private.PublicKey()),
	}

	if _, err := Dial(ctx, peer, "made-up", guest); err == nil {
		t.Fatal("connected without signing in")
	}
	impostor := peer
	impostor.Fingerprint = bcrypto.PublicFingerprint(guest.Private.PublicKey())
	if _, err := Dial(ctx, impostor, "made-up", guest); err == nil {
		t.Fatal("accepted the wrong identity")
	}
}

func TestClientTLSPinsFingerprint(t *testing.T) {
	host, guest := newIdentity(t), newIdentity(t)
	cfg := ClientTLS(guest, bcrypto.PublicFingerprint(host.Private.PublicKey()), "previous")
	if len(cfg.NextProtos) != 1 || cfg.NextProtos[0] != ALPN {
		t.Fatalf("alpn %v", cfg.NextProtos)
	}
}
