package auth

import (
	"errors"
	"strings"
	"testing"
)

const tokenHost = "192.168.1.20:8443"

func TestTokenNeedsItsPassphrase(t *testing.T) {
	g := newGuard(t, TokenHandoff)
	text := g.Token(tokenHost).Encode()
	for _, spelled := range []string{g.Passphrase(), strings.ReplaceAll(g.Passphrase(), "-", "")} {
		if strings.Contains(text, spelled) {
			t.Fatal("the token holds the passphrase")
		}
	}

	token, err := ParseToken(" " + text[:40] + "\r\n" + text[40:] + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if token.Host != tokenHost {
		t.Fatalf("host %q", token.Host)
	}
	unlock := func(passphrase string) error {
		phrase, err := token.Phrase(passphrase)
		if err != nil {
			t.Fatal(err)
		}
		keys, err := DeriveKeys(phrase, g.Salt())
		if err != nil {
			t.Fatal(err)
		}
		_, err = g.Unlock(keys.Proof, "", nil)
		return err
	}
	if err := unlock(newGuard(t, TokenHandoff).Passphrase()); !errors.Is(err, ErrToken) {
		t.Fatalf("passphrase of another share: %v", err)
	}
	typed := strings.NewReplacer("-", " ", "0", "o", "1", "l").Replace(g.Passphrase())
	if err := unlock(strings.ToLower(typed)); err != nil {
		t.Fatalf("forgiving passphrase: %v", err)
	}
	if err := g.NewPIN(); err == nil {
		t.Fatal("a token share made a PIN")
	}
}

func TestTokenTextKeepsItsFormatPrefix(t *testing.T) {
	text := newGuard(t, TokenHandoff).Token(tokenHost).Encode()
	if !strings.HasPrefix(text, "bula1-") || !IsToken(text) {
		t.Fatal("token text lost its format prefix")
	}
}

func TestParseTokenAcceptsLegacyPrefix(t *testing.T) {
	text := newGuard(t, TokenHandoff).Token(tokenHost).Encode()
	legacy := "bulla1-" + strings.TrimPrefix(text, "bula1-")
	token, err := ParseToken(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if token.Host != tokenHost || !IsToken(legacy) {
		t.Fatalf("legacy token host %q", token.Host)
	}
}

func TestParseModeAcceptsTheOldName(t *testing.T) {
	got, err := ParseMode("ticket-handoff")
	if err != nil || got != TokenHandoff {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestDamagedTokensAreRefused(t *testing.T) {
	g := newGuard(t, TokenHandoff)
	for name, text := range map[string]string{
		"cut short": g.Token(tokenHost).Encode()[:30],
		"no host":   g.Token("").Encode(),
		"path":      g.Token("example.com/x").Encode(),
		"user":      g.Token("a@example.com").Encode(),
		"not one":   "carbon-carbon",
	} {
		if _, err := ParseToken(text); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for _, typed := range []string{"", "ABCDE-FGHJK", "ABCDE-FGHJK-MNPQU"} {
		if _, err := g.Token(tokenHost).Phrase(typed); err == nil {
			t.Errorf("passphrase %q accepted", typed)
		}
	}
}
