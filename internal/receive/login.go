package receive

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/gsantiago/bulla/internal/auth"
)

// maxTokenFile is far above any real token, and keeps other files out.
const maxTokenFile = 4096

// Login is what a person enters to open a share, checked but not yet tried.
type Login struct {
	base   *url.URL
	mode   auth.Mode
	phrase string
	pin    string
}

// Place is where a share is: an address, a link that also carries the words or
// the token, or a token on its own.
type Place struct {
	address string
	secret  string
}

// ParsePlace splits what a person pasted or typed.
func ParsePlace(text string) Place {
	text = strings.TrimSpace(text)
	if auth.IsToken(text) {
		return Place{secret: text}
	}
	address, secret, _ := strings.Cut(text, "#")
	return Place{address: address, secret: secret}
}

// HasToken reports whether the share needs a passphrase and nothing else.
func (p Place) HasToken() bool { return auth.IsToken(p.secret) }

// HasWords reports whether a link already carries the words.
func (p Place) HasWords() bool { return p.secret != "" && !p.HasToken() }

// PhoneLogin signs in with the words and the PIN. The words in a link win.
func (p Place) PhoneLogin(words, pin string) (Login, error) {
	if p.HasWords() {
		words = p.secret
	}
	words, err := auth.ParseWords(words)
	if err != nil {
		return Login{}, err
	}
	pin = strings.Join(strings.Fields(pin), "")
	if len(pin) != 6 {
		return Login{}, errors.New("the PIN has 6 digits")
	}
	address := p.address
	if strings.TrimSpace(address) == "" {
		return Login{mode: auth.PhoneJoin, phrase: words, pin: pin}, nil
	}
	if _, rest, ok := strings.Cut(address, "://"); ok {
		address = rest
	}
	base, err := url.Parse("https://" + address)
	if err != nil || base.Hostname() == "" {
		return Login{}, errors.New("that address does not look right")
	}
	return Login{base: &url.URL{Scheme: "https", Host: base.Host}, mode: auth.PhoneJoin, phrase: words, pin: pin}, nil
}

// TokenLogin signs in with the token and the passphrase.
func (p Place) TokenLogin(passphrase string) (Login, error) {
	token, err := auth.ParseToken(p.secret)
	if err != nil {
		return Login{}, err
	}
	phrase, err := token.Phrase(passphrase)
	if err != nil {
		return Login{}, err
	}
	return Login{base: &url.URL{Scheme: "https", Host: token.Host}, mode: auth.TokenHandoff, phrase: phrase}, nil
}

// ReadTokenFile returns the token in a file, or false if it holds none.
func ReadTokenFile(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxTokenFile {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil || !auth.IsToken(string(data)) {
		return "", false
	}
	return strings.TrimSpace(string(data)), true
}

// onLAN reports whether the address is an IP, which cannot have a certificate
// that a public authority signed.
func (l Login) onLAN() bool {
	if l.base == nil {
		return false
	}
	return net.ParseIP(l.base.Hostname()) != nil
}

func (l Login) wormholeOnly() bool { return l.base == nil }
