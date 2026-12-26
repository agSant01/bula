// Package wormhole is Magic Wormhole transit-relay splice for two native Bula
// processes. It does not speak the mailbox, SPAKE2, or wormhole send/receive.
package wormhole

import (
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/sha512"
	"time"
)

const (
	// LabelRelay derives the 32-byte transit token sent in plaintext to the helper.
	LabelRelay = "bula-transit-relay"
	// LabelPSK derives the TLS PSK. It must differ from LabelRelay so the
	// helper cannot compute the PSK from the token it sees.
	LabelPSK = "bula-tls-psk"

	tokenSize = 32
	pskSize   = 32
	sideSize  = 8

	// Same stretch as auth.DeriveKeys. The salt is a public domain separator
	// because the share salt is not known until after the splice.
	wormholeIter = 210000
	wormholeSalt = "bula-wormhole"

	// DefaultHelper is Brian Warner's volunteer transit relay. Product bulk
	// on it is against operator intent; self-host magic-wormhole-transit-relay.
	DefaultHelper = "tcp:transit.magic-wormhole.io:4001"

	// LANWait is how long both sides prefer an existing LAN path before the relay.
	LANWait = 2 * time.Second
)

func master(secret string) ([]byte, error) {
	return pbkdf2.Key(sha512.New384, secret, []byte(wormholeSalt), wormholeIter, 48)
}

func derive(secret, label string, size int) ([]byte, error) {
	m, err := master(secret)
	if err != nil {
		return nil, err
	}
	return hkdf.Key(sha512.New384, m, nil, label, size)
}

// RelayToken is the 32-byte rendezvous token. Anyone who has it can take the
// other helper slot; TLS still needs the PSK from LabelPSK. Derived from the
// PBKDF2 master of the share phrase, never from the raw phrase.
func RelayToken(secret string) ([]byte, error) {
	return derive(secret, LabelRelay, tokenSize)
}

// TLSPSK is the 32-byte PSK for Bula hybrid TLS after ok. It is never sent
// to the helper. Derived from the PBKDF2 master of the share phrase.
func TLSPSK(secret string) ([]byte, error) {
	return derive(secret, LabelPSK, pskSize)
}
