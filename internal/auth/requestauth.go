package auth

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"strconv"
)

const requestInfo = "bula-request"

// Headers for signed requests after unlock. The MAC is useless without the
// share phrase-derived request key.
const (
	HeaderSession = "X-Bula-Session"
	HeaderSeq     = "X-Bula-Seq"
	HeaderMac     = "X-Bula-Mac"
)

var ErrReplay = fmt.Errorf("stale request sequence")

func requestKey(phrase string, salt []byte) ([]byte, error) {
	master, err := pbkdf2.Key(sha512.New384, phrase, salt, pbkdf2Iter, 48)
	if err != nil {
		return nil, err
	}
	return hkdf.Key(sha512.New384, master, nil, requestInfo, 32)
}

// RequestMAC signs one HTTP request. bodyHash is hex(SHA-384(body)) or "" for none.
func RequestMAC(phrase string, salt []byte, session string, seq uint64, method, path, query, bodyHash string) (string, error) {
	key, err := requestKey(phrase, salt)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha512.New384, key)
	_, _ = mac.Write([]byte(canonicalRequest(session, seq, method, path, query, bodyHash)))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// BodyHash returns hex(SHA-384(body)) for request signing.
func BodyHash(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	sum := sha512.Sum384(body)
	return hex.EncodeToString(sum[:])
}

func canonicalRequest(session string, seq uint64, method, path, query, bodyHash string) string {
	return "v1\n" + session + "\n" + strconv.FormatUint(seq, 10) + "\n" + method + "\n" + path + "\n" + query + "\n" + bodyHash
}
