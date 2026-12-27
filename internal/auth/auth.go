package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"
)

const (
	saltBytes    = 16
	sessionBytes = 32
	sessionIdle  = 30 * time.Minute
	// connectedFor outlasts one long poll, so a listening device stays listed.
	connectedFor = 40 * time.Second
	// maxWrongPINs counts across all devices, because one attacker can use many
	// addresses and every tunnel visitor shares one.
	maxWrongPINs = 10
	cookieName   = "bula_session"
)

var (
	ErrWords       = errors.New("the words do not match this share")
	ErrToken       = errors.New("the token and passphrase do not match this share")
	ErrPIN         = errors.New("wrong PIN")
	ErrLocked      = errors.New("too many wrong PINs, ask the sender for a new one")
	ErrRequestAuth = errors.New("request not authorized")
)

// CookieName is the recipient session cookie.
func CookieName() string { return cookieName }

// Guard admits devices that know the words and the PIN, or the token and the
// passphrase.
type Guard struct {
	mode       Mode
	words      string // PhoneJoin
	secret     []byte // TokenHandoff
	passphrase string // TokenHandoff
	salt       []byte
	keys       Keys

	mu       sync.Mutex
	pin      string
	wrong    int
	sessions map[string]*session
}

type session struct {
	device      string
	addr        string
	fingerprint string
	name        string
	since       time.Time
	lastSeen    time.Time
	seq         uint64
}

// Peer is one connected device. Addr, Since, Fingerprint, and Name are not secrets.
// Fingerprint is SHA-384 of that machine's ML-DSA-87 public key when it is a
// native Bula. Name is the short id in its cert. Neither is a login.
type Peer struct {
	ID          string `json:"id"`
	Addr        string `json:"addr,omitempty"`
	Since       int64  `json:"since,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Name        string `json:"name,omitempty"`
}

// Status is what the host sees about sign-ins.
type Status struct {
	PIN     string
	Locked  bool
	Devices []Peer // devices listening now, oldest first
}

// NewGuard makes fresh secrets for one share.
func NewGuard(mode Mode) (*Guard, error) {
	g := &Guard{mode: mode, salt: make([]byte, saltBytes), sessions: make(map[string]*session)}
	if _, err := rand.Read(g.salt); err != nil {
		return nil, err
	}
	makeSecrets := g.makeWords
	if mode == TokenHandoff {
		makeSecrets = g.makeToken
	}
	phrase, err := makeSecrets()
	if err != nil {
		return nil, err
	}
	g.keys, err = DeriveKeys(phrase, g.salt)
	return g, err
}

func (g *Guard) makeWords() (string, error) {
	var err error
	if g.words, err = randomWords(WordCount); err != nil {
		return "", err
	}
	g.pin, err = randomPIN()
	return g.words, err
}

func (g *Guard) makeToken() (string, error) {
	g.secret = make([]byte, secretBytes)
	if _, err := rand.Read(g.secret); err != nil {
		return "", err
	}
	var err error
	if g.passphrase, err = randomPassphrase(); err != nil {
		return "", err
	}
	return Token{secret: g.secret}.Phrase(g.passphrase)
}

// Mode returns how people sign in.
func (g *Guard) Mode() Mode { return g.mode }

// Words returns the share words, joined by dashes. A token share has none.
func (g *Guard) Words() string { return g.words }

// Phrase is the share secret both sides stretch into keys. A token share
// uses the token and passphrase; a phone share uses the words.
func (g *Guard) Phrase() string {
	if g.mode == TokenHandoff {
		phrase, err := Token{secret: g.secret}.Phrase(g.passphrase)
		if err != nil {
			return ""
		}
		return phrase
	}
	return g.words
}

// Token returns the token for a share at host.
func (g *Guard) Token(host string) Token { return Token{Host: host, secret: g.secret} }

// Passphrase goes with the token. A phone share has none.
func (g *Guard) Passphrase() string { return g.passphrase }

// Salt is public.
func (g *Guard) Salt() []byte { return g.salt }

// FileKey returns the application-layer encryption key.
func (g *Guard) FileKey() []byte { return g.keys.FileKey }

// Unlock returns a new session ID. PhoneJoin needs proof and pinProof bound to
// nonce from GET /hello; the PIN itself is never sent. A token share ignores
// pinProof: its proof already covers the passphrase, which is too long to guess.
func (g *Guard) Unlock(proof, pinProof string, nonce []byte) (string, error) {
	if !equal(g.keys.Proof, proof) {
		if g.mode == TokenHandoff {
			return "", ErrToken
		}
		return "", ErrWords
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.mode == PhoneJoin {
		if err := g.checkPINProof(pinProof, nonce); err != nil {
			return "", err
		}
	}
	b := make([]byte, sessionBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	device, err := g.newDevice()
	if err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	now := time.Now()
	g.sessions[id] = &session{device: device, since: now, lastSeen: now}
	return id, nil
}

// NoteAddr records where a session connected from.
func (g *Guard) NoteAddr(id, addr string) {
	if id == "" || addr == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if s, ok := g.sessions[id]; ok {
		s.addr = addr
	}
}

// NoteIdentity records the native Bula identity that presented an ML-DSA cert.
func (g *Guard) NoteIdentity(id, fingerprint, name string) {
	if id == "" || fingerprint == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if s, ok := g.sessions[id]; ok {
		s.fingerprint = fingerprint
		if name != "" {
			s.name = name
		}
	}
}

// newDevice returns a device ID that no session uses.
func (g *Guard) newDevice() (string, error) {
	for {
		device, err := randomDevice()
		if err != nil {
			return "", err
		}
		taken := func(s *session) bool { return s.device == device }
		if !slices.ContainsFunc(slices.Collect(maps.Values(g.sessions)), taken) {
			return device, nil
		}
	}
}

// Device returns the ID of the device that holds a session, or "".
func (g *Guard) Device(id string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if s, ok := g.sessions[id]; ok {
		return s.device
	}
	return ""
}

// SignOff ends a session.
func (g *Guard) SignOff(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.sessions, id)
}

// SignOffDevice ends the session for a device ID. It reports whether one was found.
func (g *Guard) SignOffDevice(device string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for id, s := range g.sessions {
		if s.device == device {
			delete(g.sessions, id)
			return true
		}
	}
	return false
}

func (g *Guard) checkPINProof(pinProof string, nonce []byte) error {
	if g.wrong >= maxWrongPINs {
		return ErrLocked
	}
	if pinProof == "" || len(nonce) == 0 {
		g.wrong++
		return ErrPIN
	}
	want, err := PinProof(g.Phrase(), g.pin, g.salt, nonce)
	if err != nil {
		return err
	}
	if !equal(want, pinProof) {
		g.wrong++
		return ErrPIN
	}
	return nil
}

// Valid reports whether a session is live, and keeps it alive.
func (g *Guard) Valid(id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.live(id)
}

func (g *Guard) live(id string) bool {
	s, ok := g.sessions[id]
	if !ok {
		return false
	}
	if time.Since(s.lastSeen) > sessionIdle {
		delete(g.sessions, id)
		return false
	}
	s.lastSeen = time.Now()
	return true
}

// AuthorizeRequest checks a signed API call and advances the session counter.
func (g *Guard) AuthorizeRequest(id string, seq uint64, method, path, query, bodyHash, mac string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.sessions[id]
	if !ok || time.Since(s.lastSeen) > sessionIdle {
		delete(g.sessions, id)
		return ErrWords
	}
	if seq == 0 || seq <= s.seq {
		return ErrReplay
	}
	want, err := RequestMAC(g.Phrase(), g.salt, id, seq, method, path, query, bodyHash)
	if err != nil {
		return err
	}
	if !equal(want, mac) {
		return ErrRequestAuth
	}
	s.seq = seq
	s.lastSeen = time.Now()
	return nil
}

// NewPIN replaces the PIN, lifts a lock, and signs off every connected device.
func (g *Guard) NewPIN() error {
	if g.mode != PhoneJoin {
		return errors.New("a Token and passphrase share has no PIN")
	}
	pin, err := randomPIN()
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pin = pin
	g.wrong = 0
	clear(g.sessions)
	return nil
}

// Status reports the PIN, the lock, and which devices are listening.
func (g *Guard) Status() Status {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := Status{PIN: g.pin, Locked: g.wrong >= maxWrongPINs, Devices: []Peer{}}
	byAge := func(a, b *session) int { return a.since.Compare(b.since) }
	for _, s := range slices.SortedFunc(maps.Values(g.sessions), byAge) {
		if time.Since(s.lastSeen) < connectedFor {
			st.Devices = append(st.Devices, Peer{
				ID:          s.device,
				Addr:        s.addr,
				Since:       s.since.Unix(),
				Fingerprint: s.fingerprint,
				Name:        s.name,
			})
		}
	}
	return st
}

func equal(want, got string) bool {
	return subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}
