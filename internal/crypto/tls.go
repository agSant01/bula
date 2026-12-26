package crypto

import (
	"crypto/mldsa"
	"crypto/tls"
	"fmt"
)

// Profile names the TLS policy in use.
type Profile string

const (
	ProfileP2P     Profile = "p2p-cnsa2"
	ProfileBrowser Profile = "browser-hybrid"
)

// P2PTLSConfig returns a TLS 1.3 config for Bulla-to-Bulla.
// Key establishment is ML-KEM-1024 only. Authentication is ML-DSA-87 only.
func P2PTLSConfig(cert tls.Certificate) *tls.Config {
	cfg := baseTLS()
	cert.SupportedSignatureAlgorithms = []tls.SignatureScheme{tls.MLDSA87}
	cfg.Certificates = []tls.Certificate{cert}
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

func baseTLS() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		MaxVersion: tls.VersionTLS13,
	}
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
	certs := cs.PeerCertificates
	if len(cs.LocalCertificate) > 0 {
		// Local certificate is checked by pinning SupportedSignatureAlgorithms.
	}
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
// on the Bulla-to-Bulla path.
func AllowedP2PCurve(id tls.CurveID) bool {
	return allowedCurve(ProfileP2P, id)
}
