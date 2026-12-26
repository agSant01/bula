package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const fileName = "config.json"

const (
	ModePhoneJoin    = "phone-join"
	ModeTokenHandoff = "token-handoff"

	ProviderCloudflare = "cloudflare"
	ProviderP2P        = "p2p"
	ProviderWormhole   = "wormhole"
	ProviderNgrok      = "ngrok"
)

// ConfigFile is the lasting settings file in the config directory.
func (p Paths) ConfigFile() string {
	return filepath.Join(p.Config, fileName)
}

// File is the on-disk Bulla configuration.
type File struct {
	Mode      string    `json:"mode"` // phone-join (Words and PIN) or token-handoff (Token and passphrase)
	Provider  string    `json:"provider"`
	Providers Providers `json:"providers"`
	Network   Network   `json:"network"`

	// Tunnel is the old shape. Load copies it into Provider and Providers.
	Tunnel Tunnel `json:"tunnel,omitempty"`
}

// Providers holds settings for each reach method. New providers add a field
// here and a row in the settings list; the layout does not change.
type Providers struct {
	Cloudflare Cloudflare `json:"cloudflare"`
	P2P        P2P        `json:"p2p"`
	Wormhole   Wormhole   `json:"wormhole"`
	Ngrok      Ngrok      `json:"ngrok"`
}

// P2P is direct Bulla-to-Bulla. It has no extra settings yet.
type P2P struct{}

// Wormhole is Magic Wormhole transit-relay splice for two native Bula processes.
// Empty Helper uses the volunteer default when this provider is selected.
type Wormhole struct {
	Helper string `json:"helper"`
}

// Ngrok publishes the origin through the user's own ngrok account and binary.
type Ngrok struct {
	Binary string `json:"binary"`
	Domain string `json:"domain"`
}

// Network is how this computer binds the origin and P2P listener.
type Network struct {
	Port      int    `json:"port"`
	Interface string `json:"interface"`
}

// Tunnel is the old config key for the default provider and cloudflared.
type Tunnel struct {
	Provider   string     `json:"provider"`
	Cloudflare Cloudflare `json:"cloudflare"`
}

// Cloudflare holds cloudflared settings.
type Cloudflare struct {
	Mode     string `json:"mode"`
	Name     string `json:"name"`
	Hostname string `json:"hostname"`
	Binary   string `json:"binary"`
}

// Default returns the built-in configuration.
func Default() File {
	cf := Cloudflare{Mode: "quick", Name: "bula", Binary: "cloudflared"}
	return File{
		Mode:     ModePhoneJoin,
		Provider: ProviderCloudflare,
		Providers: Providers{
			Cloudflare: cf,
			P2P:        P2P{},
			Wormhole:   Wormhole{},
			Ngrok:      Ngrok{Binary: "ngrok"},
		},
	}
}

// Load reads config.json or writes the default file on first use.
func Load(paths Paths) (File, error) {
	data, err := os.ReadFile(paths.ConfigFile())
	if errors.Is(err, os.ErrNotExist) {
		cfg := Default()
		if err := Save(paths, cfg); err != nil {
			return File{}, err
		}
		return cfg, nil
	}
	if err != nil {
		return File{}, fmt.Errorf("read config: %w", err)
	}

	var cfg File
	if err := json.Unmarshal(data, &cfg); err != nil {
		return File{}, fmt.Errorf("parse config: %w", err)
	}
	return cfg.Normalized(), nil
}

// Normalized fills in built-in defaults and copies the old tunnel key.
func (f File) Normalized() File {
	if f.Provider == "" && f.Tunnel.Provider != "" {
		f.Provider = f.Tunnel.Provider
	}
	if f.Providers.Cloudflare.Mode == "" && f.Tunnel.Cloudflare.Mode != "" {
		f.Providers.Cloudflare = f.Tunnel.Cloudflare
	} else if f.Tunnel.Cloudflare.Hostname != "" && f.Providers.Cloudflare.Hostname == "" {
		f.Providers.Cloudflare.Hostname = f.Tunnel.Cloudflare.Hostname
	}
	if f.Mode == "" {
		f.Mode = ModePhoneJoin
	}
	if f.Provider == "" {
		f.Provider = ProviderCloudflare
	}
	if f.Providers.Cloudflare.Binary == "" {
		f.Providers.Cloudflare.Binary = "cloudflared"
	}
	if f.Providers.Cloudflare.Mode == "" {
		f.Providers.Cloudflare.Mode = "quick"
	}
	if f.Providers.Cloudflare.Name == "" {
		f.Providers.Cloudflare.Name = "bula"
	}
	if f.Providers.Ngrok.Binary == "" {
		f.Providers.Ngrok.Binary = "ngrok"
	}
	f.Providers.Cloudflare.Hostname = cleanHost(f.Providers.Cloudflare.Hostname)
	f.Providers.Wormhole.Helper = strings.TrimSpace(f.Providers.Wormhole.Helper)
	f.Providers.Ngrok.Domain = cleanHost(f.Providers.Ngrok.Domain)
	f.Network.Interface = strings.TrimSpace(f.Network.Interface)
	f.Tunnel.Provider = f.Provider
	f.Tunnel.Cloudflare = f.Providers.Cloudflare
	return f
}

// Validate reports why this file cannot be used as-is.
func (f File) Validate() error {
	switch f.Mode {
	case ModePhoneJoin, ModeTokenHandoff:
	default:
		return fmt.Errorf("unknown join mode %q", f.Mode)
	}
	switch f.Provider {
	case ProviderCloudflare, ProviderP2P, ProviderWormhole, ProviderNgrok:
	default:
		return fmt.Errorf("unknown provider %q", f.Provider)
	}
	if f.Provider == ProviderWormhole {
		if err := checkHelper(f.Providers.Wormhole.Helper); err != nil {
			return err
		}
	}
	switch f.Providers.Cloudflare.Mode {
	case "quick", "named":
	default:
		return fmt.Errorf("unknown cloudflare mode %q", f.Providers.Cloudflare.Mode)
	}
	if f.Provider == ProviderCloudflare && f.Providers.Cloudflare.Mode == "named" {
		if err := namedHostname(f.Providers.Cloudflare.Hostname); err != nil {
			return err
		}
	}
	if f.Network.Port < 0 || f.Network.Port > 65535 {
		return fmt.Errorf("port %d is not a TCP or UDP port", f.Network.Port)
	}
	return nil
}

func checkHelper(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	s = strings.TrimPrefix(s, "tcp:")
	_, port, err := net.SplitHostPort(s)
	if err != nil {
		return fmt.Errorf("wormhole helper %q must look like tcp:host:port", strings.TrimSpace(s))
	}
	n, conv := strconv.Atoi(port)
	if conv != nil || n < 1 || n > 65535 {
		return fmt.Errorf("wormhole helper port %q is not a TCP port", port)
	}
	return nil
}

func cleanHost(h string) string {
	h = strings.TrimSpace(h)
	h = strings.TrimPrefix(h, "https://")
	h = strings.TrimPrefix(h, "http://")
	return strings.TrimRight(h, "/")
}

func namedHostname(h string) error {
	h = cleanHost(h)
	h = strings.TrimSuffix(h, ".")
	if h == "" {
		return errors.New("named tunnel needs a hostname")
	}
	if strings.ContainsAny(h, " /:") || strings.Contains(h, "..") {
		return fmt.Errorf("named tunnel hostname %q is not a valid hostname", h)
	}
	labels := strings.Split(strings.ToLower(h), ".")
	if len(labels) < 2 {
		return fmt.Errorf("named tunnel hostname %q is not a full hostname. Use one name under your domain, such as share.example.com", h)
	}
	if len(labels) >= 4 {
		return fmt.Errorf("named tunnel hostname %q is nested. Cloudflare's free certificate only covers one subdomain level (example.com and *.example.com), not names like %s", h, h)
	}
	for _, label := range labels {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("named tunnel hostname %q is not a valid hostname", h)
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' {
				continue
			}
			return fmt.Errorf("named tunnel hostname %q is not a valid hostname", h)
		}
	}
	return nil
}

// Save writes config.json.
func Save(paths Paths, cfg File) error {
	if err := os.MkdirAll(paths.Config, 0o700); err != nil {
		return err
	}
	cfg = cfg.Normalized()
	out := struct {
		Mode      string    `json:"mode"`
		Provider  string    `json:"provider"`
		Providers Providers `json:"providers"`
		Network   Network   `json:"network"`
	}{cfg.Mode, cfg.Provider, cfg.Providers, cfg.Network}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(paths.ConfigFile(), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}
