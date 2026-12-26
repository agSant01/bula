package cloudflare

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/gsantiago/bulla/internal/tunnel"
)

// ErrNotLoggedIn means named tunnels cannot run until cloudflared login finishes.
var ErrNotLoggedIn = errors.New("cloudflared is not logged in")

const loginTime = 5 * time.Minute

// Account is whether cloudflared can create a named tunnel.
type Account struct {
	Installed bool   `json:"installed"`
	LoggedIn  bool   `json:"loggedIn"`
	Detail    string `json:"detail,omitempty"`
}

// Probe reports whether this cloudflared setup can start a share, without
// starting one. A quick tunnel needs the binary. A named tunnel also needs
// a login.
func Probe(binary, mode string) error {
	return Ready(AccountStatus(binary), mode)
}

// Ready is Probe using an Account already loaded.
func Ready(acc Account, mode string) error {
	if !acc.Installed {
		if acc.Detail != "" {
			return errors.New(acc.Detail)
		}
		return errors.New("cloudflared is not installed")
	}
	if mode == "named" && !acc.LoggedIn {
		return ErrNotLoggedIn
	}
	return nil
}

// AccountStatus reports whether the binary is present and logged in.
// A quick tunnel does not need a login. A named tunnel does.
func AccountStatus(binary string) Account {
	bin := findBinary(binary, tunnel.ExtraDirs())
	if _, err := exec.LookPath(bin); err != nil {
		return Account{Detail: "cloudflared is not installed"}
	}
	cmd := exec.Command(bin, "tunnel", "list", "--output", "json")
	out, err := cmd.CombinedOutput()
	if err == nil {
		return Account{Installed: true, LoggedIn: true}
	}
	if needsLogin(out) {
		return Account{Installed: true, Detail: ErrNotLoggedIn.Error()}
	}
	return Account{Installed: true, Detail: "cloudflared could not list tunnels"}
}

// Login runs `cloudflared tunnel login`, which opens a browser.
func Login(ctx context.Context, binary string) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, loginTime)
		defer cancel()
	}
	bin := findBinary(binary, tunnel.ExtraDirs())
	if _, err := exec.LookPath(bin); err != nil {
		return errors.New("cloudflared is not installed")
	}
	cmd := exec.CommandContext(ctx, bin, "tunnel", "login")
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return errors.New("cloudflared login did not finish in time")
	}
	if needsLogin(out) {
		return ErrNotLoggedIn
	}
	return errors.New("cloudflared login did not finish")
}

func needsLogin(out []byte) bool {
	s := strings.ToLower(string(out))
	if strings.Contains(s, "origin cert") {
		return true
	}
	if strings.Contains(s, "cert.pem") {
		return true
	}
	if strings.Contains(s, "not logged in") {
		return true
	}
	if strings.Contains(s, "login") && strings.Contains(s, "tunnel") {
		return true
	}
	return strings.Contains(s, "you need to login")
}
