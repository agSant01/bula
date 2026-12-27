package crypto

import (
	"crypto/mldsa"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"slices"
)

// Profile names the TLS policy in use.
type Profile string

const (
	ProfileP2P     Profile = "p2p-cnsa2"
	ProfileBrowser Profile = "browser-hybrid"
)

// Connection is a public description of a TLS hop. CNSA is only true for
// TLS 1.3 over TCP with ML-KEM-1024, ML-DSA-87, and AES-256-GCM-SHA384.
// QUIC 1-RTT can match those algorithms; QUIC Initial cannot (RFC 9001).
type Connection struct {
	Profile           string   `json:"profile"`
	Version           string   `json:"version"`
	Cipher            string   `json:"cipher"`
	KEX               string   `json:"kex"`
	PreferredKEX      []string `json:"preferredKex"`
	PreferredTaken    bool     `json:"preferredTaken"`
	CertAlgo          string   `json:"certAlgo"`
	CertCN            string   `json:"certCN"`
	CertFingerprint   string   `json:"certFingerprint,omitempty"`
	CNSA              bool     `json:"cnsa"`
	PQC               bool     `json:"pqc"`
	KEXPQC            bool     `json:"kexPqc"`
	KEXCNSA           bool     `json:"kexCnsa"`
	CertPQC           bool     `json:"certPqc"`
	CertCNSA          bool     `json:"certCnsa"`
	Terminating       bool     `json:"terminating,omitempty"`
	TerminatingVia    string   `json:"terminatingVia,omitempty"`
	QUICInitialAES128 bool     `json:"quicInitialAes128,omitempty"`
	Note              string   `json:"note,omitempty"`
}

// P2PTLSConfig returns a TLS 1.3 config for Bula-to-Bula.
// Key establishment is ML-KEM-1024 only. Authentication is ML-DSA-87 only.
// Extra certs are the overlapping previous identity after a rotation.
func P2PTLSConfig(certs ...tls.Certificate) *tls.Config {
	cfg := baseTLS()
	out := make([]tls.Certificate, len(certs))
	copy(out, certs)
	for i := range out {
		out[i].SupportedSignatureAlgorithms = []tls.SignatureScheme{tls.MLDSA87}
	}
	cfg.Certificates = out
	cfg.CurvePreferences = []tls.CurveID{tls.MLKEM1024}
	cfg.ClientAuth = tls.RequireAnyClientCert
	cfg.InsecureSkipVerify = true
	cfg.VerifyConnection = verifyProfile(ProfileP2P)
	return cfg
}

// BrowserTLSConfig returns a TLS 1.3 config for the recipient website.
// Hybrid PQC groups are allowed so current browsers can connect.
func BrowserTLSConfig(cert tls.Certificate) *tls.Config {
	cfg := baseTLS()
	cfg.Certificates = []tls.Certificate{cert}
	cfg.CurvePreferences = []tls.CurveID{
		tls.MLKEM1024,
		tls.SecP384r1MLKEM1024,
		tls.X25519MLKEM768,
	}
	cfg.VerifyConnection = verifyProfile(ProfileBrowser)
	return cfg
}

// PublicClientTLSConfig is for a web address with a public certificate, such
// as a tunnel.
func PublicClientTLSConfig() *tls.Config {
	cfg := baseTLS()
	cfg.CurvePreferences = []tls.CurveID{
		tls.MLKEM1024,
		tls.SecP384r1MLKEM1024,
		tls.X25519MLKEM768,
	}
	cfg.VerifyConnection = verifyProfile(ProfileBrowser)
	return cfg
}

// LANClientTLSConfig is for a share on the local network, which has a
// self-signed certificate that nobody can check.
func LANClientTLSConfig() *tls.Config {
	cfg := PublicClientTLSConfig()
	cfg.InsecureSkipVerify = true
	return cfg
}

// OriginTLSConfig serves the browser origin and, when the client offers
// p2pALPN, the CNSA P2P profile on the same TCP port. QUIC is not used here.
func OriginTLSConfig(browser tls.Certificate, p2pALPNs []string, p2p ...tls.Certificate) *tls.Config {
	cfg := BrowserTLSConfig(browser)
	p2pCfg := P2PTLSConfig(p2p...)
	cfg.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		for _, alpn := range p2pALPNs {
			if slices.Contains(hello.SupportedProtos, alpn) {
				next := p2pCfg.Clone()
				next.NextProtos = []string{"h2"}
				return next, nil
			}
		}
		return nil, nil
	}
	return cfg
}

func baseTLS() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		MaxVersion: tls.VersionTLS13,
	}
}

// PreferredCurves is the server's offer order for a profile.
func PreferredCurves(profile Profile) []tls.CurveID {
	switch profile {
	case ProfileP2P:
		return []tls.CurveID{tls.MLKEM1024}
	case ProfileBrowser:
		return []tls.CurveID{tls.MLKEM1024, tls.SecP384r1MLKEM1024, tls.X25519MLKEM768}
	default:
		return nil
	}
}

// Describe reports the negotiated TLS hop. It does not claim CNSA for QUIC.
func Describe(cs tls.ConnectionState, profile Profile) Connection {
	info := Connection{
		Profile:      string(profile),
		PreferredKEX: curveNames(PreferredCurves(profile)),
	}
	if cs.Version == 0 {
		info.Note = "no TLS state on this request"
		return info.withSecurity()
	}
	info.Version = versionName(cs.Version)
	info.Cipher = tls.CipherSuiteName(cs.CipherSuite)
	info.KEX = cs.CurveID.String()
	info.PreferredTaken = len(info.PreferredKEX) > 0 && info.KEX == info.PreferredKEX[0]
	info.PQC = pqcCurve(cs.CurveID)
	cert := leafCert(cs)
	info.CertAlgo = certAlgo(cert)
	info.CertCN = certCN(cert)
	info.CertFingerprint = certFingerprint(cert)
	info.CNSA = cnsaTCP(cs, profile, cert)
	if profile == ProfileBrowser && !info.PreferredTaken && info.KEX != "" {
		info.Note = "this client did not take the server's preferred group " + info.PreferredKEX[0]
	}
	return info.withSecurity()
}

// WithCert fills certificate fields from the origin cert when the peer did not send one.
func (c Connection) WithCert(cert *x509.Certificate) Connection {
	if c.CertAlgo != "" || cert == nil {
		return c
	}
	c.CertAlgo = certAlgo(cert)
	c.CertCN = certCN(cert)
	c.CertFingerprint = certFingerprint(cert)
	return c.withSecurity()
}

// MarkQUICInitial records that this hop used QUIC, whose Initial packets are
// AES-128-GCM per RFC 9001. 1-RTT may still be AES-256; that is not CNSA 2.0.
func (c Connection) MarkQUICInitial() Connection {
	c.CNSA = false
	c.QUICInitialAES128 = true
	note := "QUIC Initial is AES-128-GCM (RFC 9001), so this hop is not CNSA 2.0. TLS 1.3 over TCP is the CNSA path."
	if c.Note == "" {
		c.Note = note
	} else {
		c.Note = c.Note + " " + note
	}
	return c.withSecurity()
}

// MarkTerminating records an edge that terminates TLS (ngrok http, a
// Cloudflare public hostname). That hop is not passthrough and not CNSA 2.0.
func (c Connection) MarkTerminating(via string) Connection {
	c.CNSA = false
	c.Terminating = true
	c.TerminatingVia = via
	note := via + " terminates TLS (not passthrough, not CNSA 2.0)"
	if c.Note == "" {
		c.Note = note
	} else {
		c.Note = c.Note + ". " + note
	}
	return c.withSecurity()
}

// withSecurity splits key-exchange flags from certificate flags. PQC stays
// the key-exchange bit so older clients still read the same JSON field.
func (c Connection) withSecurity() Connection {
	c.KEXPQC = c.PQC
	c.KEXCNSA = c.KEX == tls.MLKEM1024.String()
	c.CertPQC = c.CertAlgo == "ML-DSA-87"
	c.CertCNSA = c.CertAlgo == "ML-DSA-87"
	return c
}

func cnsaTCP(cs tls.ConnectionState, profile Profile, cert *x509.Certificate) bool {
	if profile != ProfileP2P {
		return false
	}
	if cs.Version != tls.VersionTLS13 || cs.CipherSuite != tls.TLS_AES_256_GCM_SHA384 {
		return false
	}
	if cs.CurveID != tls.MLKEM1024 {
		return false
	}
	return certAlgo(cert) == "ML-DSA-87"
}

func pqcCurve(id tls.CurveID) bool {
	return id == tls.MLKEM1024 || id == tls.SecP384r1MLKEM1024 || id == tls.X25519MLKEM768
}

func curveNames(ids []tls.CurveID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func versionName(v uint16) string {
	if v == tls.VersionTLS13 {
		return "TLS 1.3"
	}
	return fmt.Sprintf("0x%04x", v)
}

func leafCert(cs tls.ConnectionState) *x509.Certificate {
	if len(cs.PeerCertificates) > 0 {
		return cs.PeerCertificates[0]
	}
	return nil
}

// ProfileOf infers the TLS policy from a completed handshake.
func ProfileOf(cs tls.ConnectionState) Profile {
	if cs.CurveID == tls.MLKEM1024 && len(cs.PeerCertificates) > 0 {
		if pub, ok := cs.PeerCertificates[0].PublicKey.(*mldsa.PublicKey); ok && pub.Parameters() == mldsa.MLDSA87() {
			return ProfileP2P
		}
	}
	return ProfileBrowser
}

func verifyProfile(profile Profile) func(tls.ConnectionState) error {
	return func(cs tls.ConnectionState) error {
		if cs.Version != tls.VersionTLS13 {
			return fmt.Errorf("rejected TLS version %d", cs.Version)
		}
		if cs.CipherSuite != tls.TLS_AES_256_GCM_SHA384 {
			return fmt.Errorf("rejected cipher suite %s", tls.CipherSuiteName(cs.CipherSuite))
		}
		if !allowedCurve(profile, cs.CurveID) {
			return fmt.Errorf("rejected key exchange %s", cs.CurveID)
		}
		if profile == ProfileP2P {
			if err := requireMLDSACerts(cs); err != nil {
				return err
			}
		}
		return nil
	}
}

func requireMLDSACerts(cs tls.ConnectionState) error {
	// Local certificates are checked by pinning SupportedSignatureAlgorithms.
	certs := cs.PeerCertificates
	if len(certs) == 0 {
		return fmt.Errorf("missing peer certificate")
	}
	pub, ok := certs[0].PublicKey.(*mldsa.PublicKey)
	if !ok || pub.Parameters() != mldsa.MLDSA87() {
		return fmt.Errorf("peer certificate is not ML-DSA-87")
	}
	return nil
}

func allowedCurve(profile Profile, id tls.CurveID) bool {
	switch profile {
	case ProfileP2P:
		return id == tls.MLKEM1024
	case ProfileBrowser:
		return id == tls.MLKEM1024 || id == tls.SecP384r1MLKEM1024 || id == tls.X25519MLKEM768
	default:
		return false
	}
}

// AllowedBrowserCurve reports whether a negotiated group is permitted
// on the browser path.
func AllowedBrowserCurve(id tls.CurveID) bool {
	return allowedCurve(ProfileBrowser, id)
}

// AllowedP2PCurve reports whether a negotiated group is permitted
// on the Bula-to-Bula path.
func AllowedP2PCurve(id tls.CurveID) bool {
	return allowedCurve(ProfileP2P, id)
}
