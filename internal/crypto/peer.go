package crypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/sha512"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
)

// RequireMLDSA accepts only an ML-DSA-87 peer certificate.
func RequireMLDSA(rawCerts [][]byte, _ [][]*x509.Certificate) error {
	if len(rawCerts) == 0 {
		return fmt.Errorf("missing peer certificate")
	}
	cert, err := x509.ParseCertificate(rawCerts[0])
	if err != nil {
		return err
	}
	return requireMLDSAPub(cert)
}

func requireMLDSAPub(cert *x509.Certificate) error {
	pub, ok := cert.PublicKey.(*mldsa.PublicKey)
	if !ok || pub.Parameters() != mldsa.MLDSA87() {
		return fmt.Errorf("peer certificate is not ML-DSA-87")
	}
	return nil
}

// PinFingerprint verifies the peer identity fingerprint.
func PinFingerprint(want string) func([][]byte, [][]*x509.Certificate) error {
	return func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		if err := RequireMLDSA(rawCerts, nil); err != nil {
			return err
		}
		cert, err := x509.ParseCertificate(rawCerts[0])
		if err != nil {
			return err
		}
		got := PublicFingerprint(cert.PublicKey.(*mldsa.PublicKey))
		if got != want {
			return fmt.Errorf("peer fingerprint mismatch")
		}
		return nil
	}
}

// MatchFingerprint checks a completed handshake against a pinned ML-DSA fingerprint.
func MatchFingerprint(cs tls.ConnectionState, want string) error {
	if len(cs.PeerCertificates) == 0 {
		return fmt.Errorf("missing peer certificate")
	}
	if err := requireMLDSAPub(cs.PeerCertificates[0]); err != nil {
		return err
	}
	got := PublicFingerprint(cs.PeerCertificates[0].PublicKey.(*mldsa.PublicKey))
	if got != want {
		return fmt.Errorf("peer fingerprint mismatch")
	}
	return nil
}

func certAlgo(cert *x509.Certificate) string {
	if cert == nil {
		return ""
	}
	switch pub := cert.PublicKey.(type) {
	case *mldsa.PublicKey:
		if pub.Parameters() == mldsa.MLDSA87() {
			return "ML-DSA-87"
		}
		return "ML-DSA"
	case *ecdsa.PublicKey:
		if pub.Curve == elliptic.P384() {
			return "P-384 ECDSA"
		}
		return "ECDSA"
	default:
		return fmt.Sprintf("%T", cert.PublicKey)
	}
}

func certCN(cert *x509.Certificate) string {
	if cert == nil {
		return ""
	}
	return cert.Subject.CommonName
}

func certFingerprint(cert *x509.Certificate) string {
	if cert == nil {
		return ""
	}
	if pub, ok := cert.PublicKey.(*mldsa.PublicKey); ok {
		return PublicFingerprint(pub)
	}
	sum := sha512.Sum384(cert.RawSubjectPublicKeyInfo)
	return hex.EncodeToString(sum[:])
}
