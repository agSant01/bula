package crypto

import (
	"crypto"
	"crypto/cipher"
	"crypto/tls"
	_ "unsafe"
)

// TLS 1.3 cipher suites are not configurable through crypto/tls.Config.
// Pin the process to AES-256-GCM-SHA384 so Bulla never negotiates AES-128
// or ChaCha20-Poly1305. crypto/tls opens these symbols to QUIC stacks, except
// allowedCipherSuitesTLS13FIPS, which needs -checklinkname=0 at link time.
// Without that flag the build fails instead of offering AES-128.

//go:linkname defaultCipherSuitesTLS13 crypto/tls.defaultCipherSuitesTLS13
var defaultCipherSuitesTLS13 []uint16

//go:linkname defaultCipherSuitesTLS13NoAES crypto/tls.defaultCipherSuitesTLS13NoAES
var defaultCipherSuitesTLS13NoAES []uint16

//go:linkname allowedCipherSuitesTLS13FIPS crypto/tls.allowedCipherSuitesTLS13FIPS
var allowedCipherSuitesTLS13FIPS []uint16

// Mirror of crypto/tls.cipherSuiteTLS13 so the linknamed slice can be pinned.
type cipherSuiteTLS13 struct {
	id     uint16
	keyLen int
	aead   func(key, fixedNonce []byte) tlsAEAD
	hash   crypto.Hash
}

type tlsAEAD interface {
	cipher.AEAD
	explicitNonceLen() int
}

//go:linkname cipherSuitesTLS13 crypto/tls.cipherSuitesTLS13
var cipherSuitesTLS13 []*cipherSuiteTLS13

func init() {
	onlyAES256 := []uint16{tls.TLS_AES_256_GCM_SHA384}
	defaultCipherSuitesTLS13 = onlyAES256
	defaultCipherSuitesTLS13NoAES = onlyAES256
	allowedCipherSuitesTLS13FIPS = onlyAES256

	kept := cipherSuitesTLS13[:0]
	for _, suite := range cipherSuitesTLS13 {
		if suite != nil && suite.id == tls.TLS_AES_256_GCM_SHA384 {
			kept = append(kept, suite)
		}
	}
	if len(kept) == 1 {
		cipherSuitesTLS13 = kept
	}
}
