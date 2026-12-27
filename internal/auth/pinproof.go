package auth

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha512"
	"encoding/hex"
)

const pinUnlockInfo = "bula-pin-unlock"

// PinProof is HMAC-SHA384(pinKey, nonce || pin) where pinKey comes from the
// same PBKDF2 master as Proof and FileKey. The PIN never appears on the wire.
func PinProof(phrase, pin string, salt, nonce []byte) (string, error) {
	master, err := pbkdf2.Key(sha512.New384, phrase, salt, pbkdf2Iter, 48)
	if err != nil {
		return "", err
	}
	pinKey, err := pinUnlockKey(master)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha512.New384, pinKey)
	_, _ = mac.Write(nonce)
	_, _ = mac.Write([]byte(pin))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func pinUnlockKey(master []byte) ([]byte, error) {
	return hkdf.Key(sha512.New384, master, nil, pinUnlockInfo, 32)
}
