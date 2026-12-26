package auth

import (
	"fmt"
	"strings"
)

// Mode is how people sign in to a share.
type Mode string

const (
	// PhoneJoin needs six words, which the link carries, and a typed PIN.
	PhoneJoin Mode = "phone-join"
	// TokenHandoff needs a long token and a passphrase sent another way.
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
		return "", fmt.Errorf("%q is not a way to join, use %s or %s", name, PhoneJoin, TokenHandoff)
	}
}

// Label is the name people see.
func (m Mode) Label() string {
	if m == TokenHandoff {
		return "Token handoff"
	}
	return "Phone join"
}
