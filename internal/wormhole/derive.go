// Package wormhole is Magic Wormhole transit-relay splice for two native Bula
// processes. It does not speak the mailbox, SPAKE2, or wormhole send/receive.
package wormhole

import (
	"crypto/hkdf"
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

	// DefaultHelper is Brian Warner's volunteer transit relay. Product bulk
	// on it is against operator intent; self-host magic-wormhole-transit-relay.
	DefaultHelper = "tcp:transit.magic-wormhole.io:4001"

	// LANWait is how long both sides prefer an existing LAN path before the relay.
	LANWait = 2 * time.Second
)

// RelayToken is the 32-byte rendezvous token. Anyone who has it can take the
// other helper slot; TLS still needs the PSK from LabelPSK.
func RelayToken(secret string) ([]byte, error) {
	return hkdf.Key(sha512.New384, []byte(secret), nil, LabelRelay, tokenSize)
}

// TLSPSK is the 32-byte PSK for Bula hybrid TLS after ok. It is never sent
// to the helper.
func TLSPSK(secret string) ([]byte, error) {
	return hkdf.Key(sha512.New384, []byte(secret), nil, LabelPSK, pskSize)
}
