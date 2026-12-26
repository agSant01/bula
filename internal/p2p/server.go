package p2p

import (
	"context"
	"crypto/mldsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/gsantiago/bulla/internal/auth"
	bcrypto "github.com/gsantiago/bulla/internal/crypto"
	"github.com/gsantiago/bulla/internal/share"
)

// Server accepts Bulla-to-Bulla QUIC sessions.
type Server struct {
	catalog  *share.Catalog
	guard    *auth.Guard
	identity *bcrypto.Identity
	host     string
	chat     *share.Chat
	ln       *quic.Listener
}

// quicConfig keeps an idle connection open, and notices a dead one.
func quicConfig() *quic.Config {
	return &quic.Config{KeepAlivePeriod: 10 * time.Second, MaxIdleTimeout: 30 * time.Second}
}

// Listen starts a P2P listener on bind, which is host:port. An empty bind
// or a port of 0 picks a free UDP port on every interface.
func Listen(catalog *share.Catalog, guard *auth.Guard, identity *bcrypto.Identity, host string, chat *share.Chat, bind string) (*Server, error) {
	if bind == "" {
		bind = "0.0.0.0:0"
	}
	if chat == nil {
		chat = share.NewChat()
	}
	cfg := bcrypto.P2PTLSConfig(identity.Cert)
	cfg.NextProtos = []string{alpn}
	cfg.VerifyPeerCertificate = requireMLDSA
	ln, err := quic.ListenAddr(bind, cfg, quicConfig())
	if err != nil {
		return nil, err
	}
	return &Server{catalog: catalog, guard: guard, identity: identity, host: host, chat: chat, ln: ln}, nil
}

// Addr is the bound UDP address.
func (s *Server) Addr() net.Addr { return s.ln.Addr() }

// Serve accepts peers until the listener closes.
func (s *Server) Serve(ctx context.Context) error {
	for {
		conn, err := s.ln.Accept(ctx)
		if err != nil {
			return err
		}
		go s.handle(ctx, conn)
	}
}

// Close stops the listener.
func (s *Server) Close() error { return s.ln.Close() }

// handle signs a peer in on its first stream, then answers one request per
// stream so that waiting for changes does not hold up downloads.
func (s *Server) handle(ctx context.Context, conn *quic.Conn) {
	defer func() { _ = conn.CloseWithError(0, "") }()
	session, err := s.signIn(ctx, conn)
	if err != nil {
		return
	}
	for {
		stream, err := conn.AcceptStream(ctx)
		if err != nil {
			return
		}
		go s.answer(conn.Context(), stream, session)
	}
}

// signIn accepts a session that the origin issued for the words and the PIN.
func (s *Server) signIn(ctx context.Context, conn *quic.Conn) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	stream, err := conn.AcceptStream(ctx)
	if err != nil {
		return "", err
	}
	defer stream.Close()
	_ = stream.SetReadDeadline(time.Now().Add(10 * time.Second))
	var req request
	if err := readMsg(stream, maxRequest, &req); err != nil {
		return "", err
	}
	if req.Op != "auth" || !s.guard.Valid(req.Session) {
		return "", errors.New("not signed in")
	}
	if addr := conn.RemoteAddr(); addr != nil {
		host, _, err := net.SplitHostPort(addr.String())
		if err != nil {
			host = addr.String()
		}
		s.guard.NoteAddr(req.Session, host)
	}
	return req.Session, writeMsg(stream, reply{})
}

func (s *Server) answer(ctx context.Context, stream *quic.Stream, session string) {
	defer stream.Close()
	var req request
	if err := readMsg(stream, maxRequest, &req); err != nil {
		return
	}
	if !s.guard.Valid(session) {
		_ = writeMsg(stream, reply{Error: "signed out"})
		return
	}
	switch req.Op {
	case "list":
		ctx, cancel := context.WithTimeout(ctx, share.PollTime)
		defer cancel()
		list := s.catalog.Wait(ctx, req.After)
		if !s.guard.Valid(session) {
			_ = writeMsg(stream, reply{Error: "signed out"})
			return
		}
		list.Host = s.host
		_ = writeMsg(stream, reply{List: &list})
	case "chat":
		ctx, cancel := context.WithTimeout(ctx, share.PollTime)
		defer cancel()
		log := s.chat.Wait(ctx, req.After, s.guard.Device(session), false)
		if !s.guard.Valid(session) {
			_ = writeMsg(stream, reply{Error: "signed out"})
			return
		}
		_ = writeMsg(stream, reply{Chat: &log})
	case "say":
		device := s.guard.Device(session)
		if err := s.chat.Post(device, false, req.Text); err != nil {
			_ = writeMsg(stream, reply{Error: err.Error()})
			return
		}
		log := s.chat.View(device, false)
		_ = writeMsg(stream, reply{Chat: &log})
	case "get":
		s.sendFile(stream, req.ID)
	default:
		_ = writeMsg(stream, reply{Error: "unknown request"})
	}
}

func (s *Server) sendFile(stream *quic.Stream, id string) {
	f, err := s.catalog.Open(id)
	if err != nil {
		_ = writeMsg(stream, reply{Error: "that file is no longer shared"})
		return
	}
	defer f.Close()
	if err := writeMsg(stream, reply{}); err != nil {
		return
	}
	_ = bcrypto.Seal(stream, f, s.guard.FileKey(), id)
}

func requireMLDSA(rawCerts [][]byte, _ [][]*x509.Certificate) error {
	if len(rawCerts) == 0 {
		return fmt.Errorf("missing client certificate")
	}
	cert, err := x509.ParseCertificate(rawCerts[0])
	if err != nil {
		return err
	}
	pub, ok := cert.PublicKey.(*mldsa.PublicKey)
	if !ok || pub.Parameters() != mldsa.MLDSA87() {
		return fmt.Errorf("client certificate is not ML-DSA-87")
	}
	return nil
}

// PinFingerprint verifies the peer identity fingerprint.
func PinFingerprint(want string) func([][]byte, [][]*x509.Certificate) error {
	return func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		if err := requireMLDSA(rawCerts, nil); err != nil {
			return err
		}
		cert, err := x509.ParseCertificate(rawCerts[0])
		if err != nil {
			return err
		}
		got := bcrypto.PublicFingerprint(cert.PublicKey.(*mldsa.PublicKey))
		if got != want {
			return fmt.Errorf("peer fingerprint mismatch")
		}
		return nil
	}
}

// ClientTLS builds the dialing TLS config.
func ClientTLS(identity *bcrypto.Identity, fingerprint string) *tls.Config {
	cfg := bcrypto.P2PTLSConfig(identity.Cert)
	cfg.NextProtos = []string{alpn}
	cfg.ServerName = "bulla.local"
	cfg.VerifyPeerCertificate = PinFingerprint(fingerprint)
	return cfg
}
