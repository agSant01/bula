package auth

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
)

const (
	// tokenPrefix is the format version in encoded text.
	tokenPrefix = "bula1-"
	// legacyTokenPrefix is the old spelling. Existing files still parse.
	legacyTokenPrefix = "bulla1-"
	secretBytes       = 32

	// Crockford base32 has no I, L, O, or U, so it survives being read aloud.
	passphraseAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	passphraseGroups   = 3
	passphraseGroup    = 5
)

var (
	errToken      = errors.New("the token is damaged or incomplete, copy all of it again")
	errPassphrase = errors.New("the passphrase has 15 letters and digits, in three groups of five")
)

// Token finds a share and is half of its key. The passphrase is the other
// half and is never part of the token.
type Token struct {
	Host   string
	secret []byte
}

// IsToken reports whether pasted text is meant to be a token.
func IsToken(text string) bool {
	_, ok := tokenBody(text)
	return ok
}

func tokenBody(text string) (string, bool) {
	compact := strings.Join(strings.Fields(text), "")
	if body, ok := strings.CutPrefix(compact, tokenPrefix); ok {
		return body, true
	}
	return strings.CutPrefix(compact, legacyTokenPrefix)
}

// Encode returns the token as text that is safe in a link or a file.
func (t Token) Encode() string {
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(append(t.secret[:secretBytes:secretBytes], t.Host...))
}

// ParseToken reads Encode output. It ignores line breaks that mail adds.
func ParseToken(text string) (Token, error) {
	body, ok := tokenBody(text)
	if !ok {
		return Token{}, errToken
	}
	data, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || len(data) <= secretBytes {
		return Token{}, errToken
	}
	host := string(data[secretBytes:])
	if u, err := url.Parse("https://" + host); err != nil || u.Host != host {
		return Token{}, errToken
	}
	return Token{Host: host, secret: data[:secretBytes]}, nil
}

// Phrase joins both halves for DeriveKeys. web/shared/signin.js does the same.
func (t Token) Phrase(passphrase string) (string, error) {
	plain, err := parsePassphrase(passphrase)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(t.secret) + ":" + plain, nil
}

func randomPassphrase() (string, error) {
	b := make([]byte, passphraseGroups*passphraseGroup)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	var out strings.Builder
	for i, v := range b {
		if i > 0 && i%passphraseGroup == 0 {
			out.WriteByte('-')
		}
		out.WriteByte(passphraseAlphabet[v%32])
	}
	return out.String(), nil
}

// parsePassphrase forgives case, separators, and lookalike letters.
func parsePassphrase(typed string) (string, error) {
	plain := strings.NewReplacer(" ", "", "-", "", "O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(strings.TrimSpace(typed)))
	if len(plain) != passphraseGroups*passphraseGroup || strings.Trim(plain, passphraseAlphabet) != "" {
		return "", errPassphrase
	}
	return plain, nil
}
