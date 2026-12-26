package auth

import (
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/sha512"
	"encoding/hex"
)

const pbkdf2Iter = 210000

// Keys are what both sides derive from the words, or from the token and the
// passphrase. Neither those nor FileKey are ever sent. Proof is, and reveals neither.
type Keys struct {
	Proof   string
	FileKey []byte
}

// DeriveKeys stretches parsed words or a token phrase. web/shared/decrypt.js does the same.
func DeriveKeys(phrase string, salt []byte) (Keys, error) {
	master, err := pbkdf2.Key(sha512.New384, phrase, salt, pbkdf2Iter, 48)
	if err != nil {
		return Keys{}, err
	}
	proof, err := hkdf.Key(sha512.New384, master, nil, "bulla-auth", 32)
	if err != nil {
		return Keys{}, err
	}
	fileKey, err := hkdf.Key(sha512.New384, master, nil, "bulla-files", 32)
	if err != nil {
		return Keys{}, err
	}
	return Keys{Proof: hex.EncodeToString(proof), FileKey: fileKey}, nil
}
