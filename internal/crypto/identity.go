package crypto

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha512"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	identityKeyFile      = "identity.pem"
	identityCertFile     = "identity.crt"
	identityPrevKeyFile  = "identity.prev.pem"
	identityPrevCertFile = "identity.prev.crt"
	identityMetaFile     = "identity.meta.json"
	browserKeyFile       = "browser.pem"
	browserCertFile      = "browser.crt"
	identityCN           = "bulla-p2p"

	// IdentityOverlap is how long the previous ML-DSA identity still counts
	// as a pin after RotateIdentity. After this, old fingerprints stop matching.
	IdentityOverlap = time.Hour
)

var identityOverlap = IdentityOverlap

// Identity is the long-lived ML-DSA-87 peer identity.
type Identity struct {
	Private *mldsa.PrivateKey
	Cert    tls.Certificate
	Name    string // short id in the cert URI SAN; not a login

	prevPrivate *mldsa.PrivateKey
	prevCert    tls.Certificate
	prevUntil   time.Time
}

type identityMeta struct {
	PreviousUntil time.Time `json:"previousUntil"`
}

// LoadOrCreateIdentity loads or creates the P2P identity in dataDir.
func LoadOrCreateIdentity(dataDir string) (*Identity, error) {
	return LoadNamedIdentity(dataDir, "")
}

// LoadNamedIdentity loads or creates the P2P identity and puts name in the
// certificate URI SAN (bula://id/<name>) when name is not empty. Re-issuing
// the cert to add the SAN does not change the fingerprint.
func LoadNamedIdentity(dataDir, name string) (*Identity, error) {
	keyPath := filepath.Join(dataDir, identityKeyFile)
	certPath := filepath.Join(dataDir, identityCertFile)
	var id *Identity
	var err error
	if fileExists(keyPath) && fileExists(certPath) {
		id, err = loadIdentity(keyPath, certPath)
		if err != nil {
			return nil, err
		}
	} else {
		id, err = createIdentity(dataDir, name)
		if err != nil {
			return nil, err
		}
	}
	if err := id.attachPrevious(dataDir); err != nil {
		return nil, err
	}
	return ensureIdentityName(dataDir, name, id)
}

// RotateIdentity generates a new ML-DSA-87 key and cert. The previous identity
// stays on disk until IdentityOverlap so in-flight pins of the old fingerprint
// still match. After that, old fingerprints stop matching. A live share keeps
// the identity it started with until it stops.
func RotateIdentity(dataDir, name string) (*Identity, error) {
	current, err := LoadNamedIdentity(dataDir, name)
	if err != nil {
		return nil, err
	}
	priv, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return nil, fmt.Errorf("generate ML-DSA-87: %w", err)
	}
	cert, err := selfSigned(priv, priv.PublicKey(), identityCN, name)
	if err != nil {
		return nil, err
	}
	dropPrevious(dataDir)
	if err := os.Rename(filepath.Join(dataDir, identityKeyFile), filepath.Join(dataDir, identityPrevKeyFile)); err != nil {
		return nil, err
	}
	if err := os.Rename(filepath.Join(dataDir, identityCertFile), filepath.Join(dataDir, identityPrevCertFile)); err != nil {
		return nil, err
	}
	until := time.Now().Add(identityOverlap)
	if err := writeIdentityMeta(dataDir, identityMeta{PreviousUntil: until}); err != nil {
		return nil, err
	}
	if err := writeIdentityFiles(dataDir, identityKeyFile, identityCertFile, priv, cert); err != nil {
		return nil, err
	}
	return &Identity{
		Private:     priv,
		Cert:        cert,
		Name:        name,
		prevPrivate: current.Private,
		prevCert:    current.Cert,
		prevUntil:   until,
	}, nil
}

func createIdentity(dataDir, name string) (*Identity, error) {
	priv, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return nil, fmt.Errorf("generate ML-DSA-87: %w", err)
	}
	cert, err := selfSigned(priv, priv.PublicKey(), identityCN, name)
	if err != nil {
		return nil, err
	}
	if err := writeIdentityFiles(dataDir, identityKeyFile, identityCertFile, priv, cert); err != nil {
		return nil, err
	}
	return &Identity{Private: priv, Cert: cert, Name: name}, nil
}

func writeIdentityFiles(dataDir, keyFile, certFile string, priv *mldsa.PrivateKey, cert tls.Certificate) error {
	if err := writeKey(filepath.Join(dataDir, keyFile), priv); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataDir, certFile), pemCert(cert.Certificate[0]), 0o600)
}

func writeIdentityMeta(dataDir string, meta identityMeta) error {
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataDir, identityMetaFile), append(data, '\n'), 0o600)
}

func (id *Identity) attachPrevious(dataDir string) error {
	raw, err := os.ReadFile(filepath.Join(dataDir, identityMetaFile))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var meta identityMeta
	if err := json.Unmarshal(raw, &meta); err != nil || !time.Now().Before(meta.PreviousUntil) {
		dropPrevious(dataDir)
		return nil
	}
	prev, err := loadIdentity(filepath.Join(dataDir, identityPrevKeyFile), filepath.Join(dataDir, identityPrevCertFile))
	if err != nil {
		dropPrevious(dataDir)
		return nil
	}
	id.prevPrivate = prev.Private
	id.prevCert = prev.Cert
	id.prevUntil = meta.PreviousUntil
	return nil
}

func dropPrevious(dataDir string) {
	_ = os.Remove(filepath.Join(dataDir, identityPrevKeyFile))
	_ = os.Remove(filepath.Join(dataDir, identityPrevCertFile))
	_ = os.Remove(filepath.Join(dataDir, identityMetaFile))
}

func ensureIdentityName(dataDir, name string, id *Identity) (*Identity, error) {
	if name == "" {
		if got := certName(parseLeaf(id.Cert)); got != "" {
			id.Name = got
		}
		return id, nil
	}
	id.Name = name
	if certName(parseLeaf(id.Cert)) == name {
		return id, nil
	}
	cert, err := selfSigned(id.Private, id.Private.PublicKey(), identityCN, name)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dataDir, identityCertFile), pemCert(cert.Certificate[0]), 0o600); err != nil {
		return nil, err
	}
	id.Cert = cert
	return id, nil
}

// Fingerprint is SHA-384 of the current ML-DSA-87 public key, used as the pin.
func (id *Identity) Fingerprint() string {
	if id == nil || id.Private == nil {
		return ""
	}
	return PublicFingerprint(id.Private.PublicKey())
}

// PreviousFingerprint is the overlapping pin, or empty after IdentityOverlap.
func (id *Identity) PreviousFingerprint() string {
	if id == nil || id.prevPrivate == nil || !id.prevLive() {
		return ""
	}
	return PublicFingerprint(id.prevPrivate.PublicKey())
}

// PreviousUntil is when the previous fingerprint stops matching.
func (id *Identity) PreviousUntil() time.Time {
	if id == nil || !id.prevLive() {
		return time.Time{}
	}
	return id.prevUntil
}

// Fingerprints is the current pin and, during overlap, the previous pin.
func (id *Identity) Fingerprints() []string {
	if id == nil {
		return nil
	}
	out := []string{id.Fingerprint()}
	if prev := id.PreviousFingerprint(); prev != "" && prev != out[0] {
		out = append(out, prev)
	}
	return out
}

// TLSCertificates is the current cert and, during overlap, the previous cert.
func (id *Identity) TLSCertificates() []tls.Certificate {
	if id == nil {
		return nil
	}
	certs := []tls.Certificate{id.Cert}
	if id.prevLive() && len(id.prevCert.Certificate) > 0 {
		certs = append(certs, id.prevCert)
	}
	return certs
}

func (id *Identity) prevLive() bool {
	return id != nil && id.prevPrivate != nil && time.Now().Before(id.prevUntil)
}

// LoadOrCreateBrowserCert loads or creates the P-384 origin certificate
// used by the local HTTPS recipient site. Browsers do not yet accept ML-DSA.
func LoadOrCreateBrowserCert(dataDir string) (tls.Certificate, error) {
	keyPath := filepath.Join(dataDir, browserKeyFile)
	certPath := filepath.Join(dataDir, browserCertFile)
	if fileExists(keyPath) && fileExists(certPath) {
		return loadTLSCert(keyPath, certPath)
	}
	priv, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate P-384: %w", err)
	}
	cert, err := selfSigned(priv, priv.Public(), "bulla-browser", "")
	if err != nil {
		return tls.Certificate{}, err
	}
	if err := writeKey(keyPath, priv); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(certPath, pemCert(cert.Certificate[0]), 0o600); err != nil {
		return tls.Certificate{}, err
	}
	return cert, nil
}

// PublicFingerprint returns a SHA-384 hex fingerprint of an ML-DSA public key.
func PublicFingerprint(pub *mldsa.PublicKey) string {
	sum := sha512.Sum384(pub.Bytes())
	return hex.EncodeToString(sum[:])
}

func loadIdentity(keyPath, certPath string) (*Identity, error) {
	pair, err := loadTLSCert(keyPath, certPath)
	if err != nil {
		return nil, err
	}
	priv, ok := pair.PrivateKey.(*mldsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("identity key is not ML-DSA-87")
	}
	if priv.PublicKey().Parameters() != mldsa.MLDSA87() {
		return nil, fmt.Errorf("identity key is not ML-DSA-87")
	}
	return &Identity{Private: priv, Cert: pair, Name: certName(parseLeaf(pair))}, nil
}

func loadTLSCert(keyPath, certPath string) (tls.Certificate, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return tls.Certificate{}, err
	}
	der, err := readPrivate(keyPath)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	return tls.X509KeyPair(certPEM, keyPEM)
}

func readPrivate(keyPath string) ([]byte, error) {
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("identity key is not PEM")
	}
	dir := filepath.Dir(keyPath)
	switch block.Type {
	case encryptedKeyType:
		return openPrivate(block.Bytes, dir)
	case "PRIVATE KEY":
		if err := writeSealedKey(keyPath, block.Bytes); err != nil {
			return nil, err
		}
		return block.Bytes, nil
	default:
		return nil, fmt.Errorf("identity key PEM type %q", block.Type)
	}
}

func selfSigned(priv crypto.Signer, pub crypto.PublicKey, cn, name string) (tls.Certificate, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: cn, Organization: []string{"bulla"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:     []string{"localhost", "bulla.local"},
	}
	if name != "" {
		tmpl.URIs = []*url.URL{{Scheme: "bula", Host: "id", Path: "/" + name}}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("create certificate: %w", err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}, nil
}

func parseLeaf(cert tls.Certificate) *x509.Certificate {
	if len(cert.Certificate) == 0 {
		return nil
	}
	parsed, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil
	}
	return parsed
}

func certName(cert *x509.Certificate) string {
	if cert == nil {
		return ""
	}
	for _, u := range cert.URIs {
		if u == nil || u.Scheme != "bula" || u.Host != "id" {
			continue
		}
		if name := strings.TrimPrefix(u.Path, "/"); name != "" {
			return name
		}
	}
	return ""
}

func writeKey(path string, key crypto.PrivateKey) error {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	return writeSealedKey(path, der)
}

func writeSealedKey(path string, der []byte) error {
	sealed, err := sealPrivate(der, filepath.Dir(path))
	if err != nil {
		return err
	}
	block := pem.EncodeToMemory(&pem.Block{Type: encryptedKeyType, Bytes: sealed})
	return os.WriteFile(path, block, 0o600)
}

func pemCert(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
