package cloudflare

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gsantiago/bulla/internal/tunnel"
)

func (t *Tunnel) namedName() string {
	if t.cfg.Name != "" {
		return t.cfg.Name
	}
	return "bula"
}

func (t *Tunnel) namedZone() string {
	if t.zone == nil {
		return ""
	}
	zone, err := t.zone()
	if err != nil {
		return ""
	}
	return zone
}

// ensureNamed makes Bula's own locally-managed tunnel and points the hostname
// at it. It does not read or write other apps' cloudflared YAML files.
func (t *Tunnel) ensureNamed() error {
	if err := CheckHostname(t.cfg.Hostname, t.namedZone()); err != nil {
		return err
	}
	name := t.namedName()
	bin := findBinary(t.cfg.Binary, tunnel.ExtraDirs())
	has, err := namedExists(bin, name)
	if err != nil {
		return err
	}
	if !has {
		if _, err := runCloudflared(bin, "tunnel", "create", name); err != nil {
			return fmt.Errorf("create named tunnel: %w", err)
		}
	}
	// Overwrite so a hostname that used to point at another tunnel, such as
	// oneflare, is moved to this one.
	out, err := runCloudflared(bin, "tunnel", "route", "dns", "--overwrite-dns", name, t.cfg.Hostname)
	if err != nil {
		return fmt.Errorf("route hostname to named tunnel: %w", err)
	}
	if err := routedMismatch(t.cfg.Hostname, out); err != nil {
		return err
	}
	return nil
}

func namedExists(bin, name string) (bool, error) {
	cmd := exec.Command(bin, "tunnel", "list", "--output", "json")
	out, err := cmd.Output()
	if err != nil {
		return false, fmt.Errorf("list tunnels: %w", exitErr(err))
	}
	var rows []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(out, &rows); err != nil {
		return false, fmt.Errorf("list tunnels: %w", err)
	}
	for _, row := range rows {
		if row.Name == name {
			return true, nil
		}
	}
	return false, nil
}

func runCloudflared(bin string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%w: %s", exitErr(err), summarizeCloudflared(out))
	}
	return string(out), nil
}

func exitErr(err error) error {
	if x, ok := err.(*exec.ExitError); ok {
		return fmt.Errorf("cloudflared exited %d", x.ExitCode())
	}
	return err
}

// summarizeCloudflared keeps the reason, not credentials or file paths.
func summarizeCloudflared(out []byte) string {
	line := strings.TrimSpace(string(out))
	if i := strings.LastIndex(line, "\n"); i >= 0 {
		line = strings.TrimSpace(line[i+1:])
	}
	if line == "" {
		return "no output"
	}
	if len(line) > 160 {
		line = line[:160]
	}
	return line
}

// writeNamedConfig is a Bula-owned ingress file. It lives in the config
// directory and is rewritten for each share. It is not ~/.cloudflared/oneflare.yml.
func (t *Tunnel) writeNamedConfig(localURL string) (string, error) {
	path := t.cfg.IngressFile
	if path == "" {
		return "", fmt.Errorf("cloudflare named tunnel requires ingress file")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	body := fmt.Sprintf("tunnel: %s\ningress:\n  - hostname: %q\n    service: %q\n    originRequest:\n      noTLSVerify: true\n  - service: http_status:404\n",
		t.namedName(), t.cfg.Hostname, localURL)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return "", err
	}
	return path, nil
}
