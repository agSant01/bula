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
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

const (
	identityKeyFile  = "identity.pem"
	identityCertFile = "identity.crt"
	browserKeyFile   = "browser.pem"
	browserCertFile  = "browser.crt"
)

// Identity is the long-lived ML-DSA-87 peer identity.
type Identity struct {
	Private *mldsa.PrivateKey
	Cert    tls.Certificate
}

// LoadOrCreateIdentity loads or creates the P2P identity in dataDir.
func LoadOrCreateIdentity(dataDir string) (*Identity, error) {
	keyPath := filepath.Join(dataDir, identityKeyFile)
	certPath := filepath.Join(dataDir, identityCertFile)
	if fileExists(keyPath) && fileExists(certPath) {
		id, err := loadIdentity(keyPath, certPath)
		return id, err
	}
	priv, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return nil, fmt.Errorf("generate ML-DSA-87: %w", err)
	}
	cert, err := selfSigned(priv, priv.PublicKey(), "bulla-p2p")
	if err != nil {
		return nil, err
	}
	if err := writeKey(keyPath, priv); err != nil {
		return nil, err
	}
	if err := os.WriteFile(certPath, pemCert(cert.Certificate[0]), 0o600); err != nil {
		return nil, err
	}
	return &Identity{Private: priv, Cert: cert}, nil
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
	cert, err := selfSigned(priv, priv.Public(), "bulla-browser")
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
	return &Identity{Private: priv, Cert: pair}, nil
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

func selfSigned(priv crypto.Signer, pub crypto.PublicKey, cn string) (tls.Certificate, error) {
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
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("create certificate: %w", err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}, nil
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
