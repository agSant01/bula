package share

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gsantiago/bula/internal/auth"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
)

const unlockNonceBytes = 16
const unlockNonceTTL = 5 * time.Minute

var errUnlockNonce = errors.New("stale or unknown unlock nonce")

const contentSecurityPolicy = "default-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

type hopAuthKey struct{}

// PollTime bounds one wait for changes. cloudflared quick tunnels do not carry
// server-sent events, and cut requests that stay silent for 100 seconds.
const PollTime = 25 * time.Second

// Labels for sealed items that are not files.
const (
	ItemList = "list"
	ItemPeer = "peer"
	// ItemDevice is the caller's own Device.
	ItemDevice = "device"
)

// Hello is what anyone at the address may know: how to sign in, and the salt.
// Nonce is one-time and must be sent back inside POST /unlock as pinProof input.
type Hello struct {
	Mode  auth.Mode `json:"mode"`
	Salt  string    `json:"salt"`
	Nonce string    `json:"nonce,omitempty"`
}

// Device tells a signed-in device its own ID and the sender's ID. Other
// connected devices are only on the sender's list. HostFingerprint is SHA-384
// of the sender's ML-DSA-87 public key. HostName is the short id in that cert.
// Neither is a login.
type Device struct {
	ID              string `json:"id"`
	Host            string `json:"host"`
	HostFingerprint string `json:"hostFingerprint,omitempty"`
	HostName        string `json:"hostName,omitempty"`
	Addr            string `json:"addr,omitempty"`
	Since           int64  `json:"since,omitempty"`
}

// Unlock is the sign-in request. Words and PIN shares send proof and pinProof,
// not the PIN itself. Nonce must match the last GET /hello.
type Unlock struct {
	Proof    string `json:"proof"`
	PINProof string `json:"pinProof,omitempty"`
	Nonce    string `json:"nonce,omitempty"`
}

// Server is the recipient origin. Everything it says about the files is sealed
// with the share key, so a tunnel provider cannot read names or contents.
type Server struct {
	catalog         *Catalog
	guard           *auth.Guard
	assets          fs.FS
	peer            []byte
	host            string
	chat            *Chat
	mux             *http.ServeMux
	originCert      *x509.Certificate
	edge            string
	terminating     bool
	hostFingerprint string
	hostName        string

	hopMu sync.Mutex
	hops  map[string]bcrypto.Connection

	unlockMu     sync.Mutex
	unlockNonces map[string]time.Time
}

// NewServer builds the read-only origin handler. assets is the embedded web
// tree. peer tells another Bula how to connect directly. host is this
// computer's instance ID.
func NewServer(catalog *Catalog, guard *auth.Guard, assets fs.FS, peer []byte, host string, chat *Chat) *Server {
	if chat == nil {
		chat = NewChat()
	}
	s := &Server{
		catalog: catalog, guard: guard, assets: assets, peer: peer, host: host, chat: chat,
		mux: http.NewServeMux(), hops: map[string]bcrypto.Connection{}, unlockNonces: map[string]time.Time{},
	}
	s.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, s.assets, "receive/index.html")
	})
	s.mux.HandleFunc("GET /shared/{path...}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, s.assets, "shared/"+r.PathValue("path"))
	})
	s.mux.HandleFunc("GET /words.txt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, auth.WordList)
	})
	s.mux.HandleFunc("GET /hello", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		nonce, err := s.mintUnlockNonce()
		if err != nil {
			http.Error(w, "hello", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(Hello{
			Mode:  s.guard.Mode(),
			Salt:  hex.EncodeToString(s.guard.Salt()),
			Nonce: nonce,
		})
	})
	s.mux.HandleFunc("GET /connection", s.connection)
	s.mux.HandleFunc("POST /unlock", s.unlock)
	s.mux.HandleFunc("GET /files", s.signedIn(s.listFiles))
	s.mux.HandleFunc("GET /files/{id}", s.signedIn(s.download))
	s.mux.HandleFunc("GET /device", s.signedIn(s.device))
	s.mux.HandleFunc("POST /signoff", s.signedIn(s.signOff))
	s.mux.HandleFunc("GET /peer", s.signedIn(func(w http.ResponseWriter, _ *http.Request) {
		s.seal(w, bytes.NewReader(s.peer), ItemPeer)
	}))
	s.mux.HandleFunc("GET /chat", s.signedIn(s.listChat))
	s.mux.HandleFunc("POST /chat", s.signedIn(s.postChat))
	return s
}

// SetHostIdentity is the sender's ML-DSA pin and short cert id, for native receive.
func (s *Server) SetHostIdentity(fingerprint, name string) {
	s.hostFingerprint = fingerprint
	s.hostName = name
}

// SetOriginCert is the certificate this origin presents, for "See my connection".
func (s *Server) SetOriginCert(cert tls.Certificate) {
	if len(cert.Certificate) == 0 {
		return
	}
	parsed, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return
	}
	s.originCert = parsed
}

// SetEdge records a TLS-terminating publisher such as ngrok or Cloudflare.
func (s *Server) SetEdge(name string, terminating bool) {
	s.edge = name
	s.terminating = terminating
}

// UnauthenticatedHop marks requests that arrived through a hop that is not
// authenticated, such as the volunteer Wormhole helper.
func UnauthenticatedHop(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), hopAuthKey{}, true)))
	})
}

// Handler adds the headers every response carries.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) connection(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.hopInfo(r))
}

// hopInfo is the TLS hop this request arrived on, for "See my connection".
func (s *Server) hopInfo(r *http.Request) bcrypto.Connection {
	cs := tls.ConnectionState{}
	if r.TLS != nil {
		cs = *r.TLS
	}
	profile := bcrypto.ProfileOf(cs)
	if profile != bcrypto.ProfileP2P {
		profile = bcrypto.ProfileBrowser
	}
	info := bcrypto.Describe(cs, profile).WithCert(s.originCert)
	if s.terminating && s.edge != "" {
		info = info.MarkTerminating(s.edge)
	}
	return info
}

// OriginConnection is what this share offers on the website path, before a
// device has negotiated a hop.
func (s *Server) OriginConnection() bcrypto.Connection {
	info := bcrypto.Connection{
		Profile: string(bcrypto.ProfileBrowser),
		Note:    "website path this share offers. A connected device shows the hop it actually used. Native Bula-to-Bula uses p2p-cnsa2.",
	}
	for _, id := range bcrypto.PreferredCurves(bcrypto.ProfileBrowser) {
		info.PreferredKEX = append(info.PreferredKEX, id.String())
	}
	info = info.WithCert(s.originCert)
	if s.terminating && s.edge != "" {
		info = info.MarkTerminating(s.edge)
	}
	return info
}

// DeviceConnection is the last TLS hop recorded for a signed-in device.
func (s *Server) DeviceConnection(id string) (bcrypto.Connection, bool) {
	s.hopMu.Lock()
	defer s.hopMu.Unlock()
	info, ok := s.hops[id]
	return info, ok
}

func (s *Server) noteHop(r *http.Request, session string) {
	id := s.guard.Device(session)
	if id == "" {
		return
	}
	s.hopMu.Lock()
	s.hops[id] = s.hopInfo(r)
	s.hopMu.Unlock()
}

func (s *Server) unlock(w http.ResponseWriter, r *http.Request) {
	var req Unlock
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var nonce []byte
	if s.guard.Mode() == auth.PhoneJoin {
		raw, err := hex.DecodeString(req.Nonce)
		if err != nil || len(raw) != unlockNonceBytes || !s.consumeUnlockNonce(req.Nonce) {
			http.Error(w, errUnlockNonce.Error(), http.StatusBadRequest)
			return
		}
		nonce = raw
	}
	id, err := s.guard.Unlock(req.Proof, req.PINProof, nonce)
	if err != nil {
		http.Error(w, err.Error(), unlockStatus(err))
		return
	}
	// A browser that signs in again stays the same device. Its other tabs share
	// the cookie.
	if current := sessionID(r); s.guard.Valid(current) {
		s.guard.SignOff(id)
		id = current
	}
	s.guard.NoteAddr(id, clientAddr(r))
	s.notePeer(r, id)
	s.noteHop(r, id)
	http.SetCookie(w, sessionCookie(id))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) mintUnlockNonce() (string, error) {
	b := make([]byte, unlockNonceBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	n := hex.EncodeToString(b)
	s.unlockMu.Lock()
	defer s.unlockMu.Unlock()
	now := time.Now()
	for key, exp := range s.unlockNonces {
		if now.After(exp) {
			delete(s.unlockNonces, key)
		}
	}
	s.unlockNonces[n] = now.Add(unlockNonceTTL)
	return n, nil
}

func (s *Server) consumeUnlockNonce(n string) bool {
	s.unlockMu.Lock()
	defer s.unlockMu.Unlock()
	exp, ok := s.unlockNonces[n]
	if !ok || time.Now().After(exp) {
		return false
	}
	delete(s.unlockNonces, n)
	return true
}

func sessionCookie(id string) *http.Cookie {
	return &http.Cookie{
		Name:     auth.CookieName(),
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}
}

func (s *Server) device(w http.ResponseWriter, r *http.Request) {
	data, err := json.Marshal(s.people(sessionID(r)))
	if err != nil {
		http.Error(w, "device", http.StatusInternalServerError)
		return
	}
	s.seal(w, bytes.NewReader(data), ItemDevice)
}

func (s *Server) people(session string) Device {
	id := s.guard.Device(session)
	d := Device{ID: id, Host: s.host, HostFingerprint: s.hostFingerprint, HostName: s.hostName}
	for _, p := range s.guard.Status().Devices {
		if p.ID == id {
			d.Addr, d.Since = p.Addr, p.Since
			break
		}
	}
	return d
}

func (s *Server) notePeer(r *http.Request, session string) {
	if r.TLS == nil {
		return
	}
	peer := bcrypto.IdentityOf(*r.TLS)
	s.guard.NoteIdentity(session, peer.Fingerprint, peer.Name)
}

func clientAddr(r *http.Request) string {
	if r.Context().Value(hopAuthKey{}) != nil {
		return ""
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) signOff(w http.ResponseWriter, r *http.Request) {
	if id := s.guard.Device(sessionID(r)); id != "" {
		s.hopMu.Lock()
		delete(s.hops, id)
		s.hopMu.Unlock()
	}
	s.guard.SignOff(sessionID(r))
	expired := sessionCookie("")
	expired.MaxAge = -1
	http.SetCookie(w, expired)
	w.WriteHeader(http.StatusNoContent)
}

// sessionID returns the caller's session, or "" without one.
func sessionID(r *http.Request) string {
	c, err := r.Cookie(auth.CookieName())
	if err != nil {
		return ""
	}
	return c.Value
}

func unlockStatus(err error) int {
	switch {
	case errors.Is(err, auth.ErrWords), errors.Is(err, auth.ErrToken):
		return http.StatusForbidden
	case errors.Is(err, auth.ErrPIN):
		return http.StatusUnauthorized
	case errors.Is(err, auth.ErrLocked):
		return http.StatusLocked
	default:
		return http.StatusInternalServerError
	}
}

func (s *Server) signedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.guard.Valid(sessionID(r)) {
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		s.notePeer(r, sessionID(r))
		s.noteHop(r, sessionID(r))
		next(w, r)
	}
}

// listFiles answers at once unless the caller already has this revision.
func (s *Server) listFiles(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	ctx, cancel := context.WithTimeout(r.Context(), PollTime)
	defer cancel()
	list := s.catalog.Wait(ctx, after)
	if !s.guard.Valid(sessionID(r)) {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	list.Host = s.host
	data, err := json.Marshal(list)
	if err != nil {
		http.Error(w, "list", http.StatusInternalServerError)
		return
	}
	s.seal(w, bytes.NewReader(data), ItemList)
}

func (s *Server) listChat(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	ctx, cancel := context.WithTimeout(r.Context(), PollTime)
	defer cancel()
	log := s.chat.Wait(ctx, after, s.guard.Device(sessionID(r)), false)
	if !s.guard.Valid(sessionID(r)) {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	data, err := json.Marshal(log)
	if err != nil {
		http.Error(w, "chat", http.StatusInternalServerError)
		return
	}
	s.seal(w, bytes.NewReader(data), ItemChat)
}

func (s *Server) postChat(w http.ResponseWriter, r *http.Request) {
	plain, err := s.open(io.LimitReader(r.Body, 32<<10), ItemChatIn)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var in ChatIn
	if err := json.Unmarshal(plain, &in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	device := s.guard.Device(sessionID(r))
	if err := s.chat.Post(device, false, in.Text); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	log := s.chat.View(device, false)
	data, err := json.Marshal(log)
	if err != nil {
		http.Error(w, "chat", http.StatusInternalServerError)
		return
	}
	s.seal(w, bytes.NewReader(data), ItemChat)
}

func (s *Server) open(src io.Reader, item string) ([]byte, error) {
	var plain bytes.Buffer
	if err := bcrypto.Open(&plain, src, s.guard.FileKey(), item); err != nil {
		return nil, err
	}
	return plain.Bytes(), nil
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	f, err := s.catalog.Open(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	s.seal(w, f, id)
}

func (s *Server) seal(w http.ResponseWriter, src io.Reader, item string) {
	w.Header().Set("Content-Type", "application/octet-stream")
	_ = bcrypto.Seal(w, src, s.guard.FileKey(), item)
}

// Listen binds the origin to one address. Port 0 picks a free port.
func Listen(ip string, port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
}

// ServeHTTPS serves the origin with TLS 1.3.
func ServeHTTPS(ln net.Listener, tlsConf *tls.Config, handler http.Handler) *http.Server {
	srv := &http.Server{
		Handler:           handler,
		TLSConfig:         tlsConf,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	return srv
}
