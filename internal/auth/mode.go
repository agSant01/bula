package auth

import (
	"fmt"
	"strings"
)

// Mode is the join mode: Words and PIN, or Token and passphrase.
type Mode string

const (
	// PhoneJoin is the Words and PIN join mode. The QR and link carry the
	// six words. The PIN is separate.
	PhoneJoin Mode = "phone-join"
	// TokenHandoff is the Token and passphrase join mode. The QR and link
	// carry the token. The passphrase is separate. Longer secrets.
	TokenHandoff Mode = "token-handoff"
)

// ParseMode checks a mode that a person or a page named.
func ParseMode(name string) (Mode, error) {
	switch strings.ToLower(name) {
	case string(PhoneJoin):
		return PhoneJoin, nil
	case string(TokenHandoff), "ticket-handoff":
		return TokenHandoff, nil
	default:
		return "", fmt.Errorf("%q is not a join mode, use %s (words and PIN) or %s (token and passphrase)", name, PhoneJoin, TokenHandoff)
	}
}

// Label is the name people see.
func (m Mode) Label() string {
	if m == TokenHandoff {
		return "Token and passphrase"
	}
	return "Words and PIN"
}
