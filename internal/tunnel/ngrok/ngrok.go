// Package ngrok publishes the local origin through the user's ngrok agent.
// Bula does not provide an ngrok account. Default ngrok http terminates TLS
// in ngrok's cloud: not passthrough, not CNSA 2.0. They can see paths,
// proof, and pinProof, not the PIN digits; file bytes stay mnemonic-encrypted.
package ngrok

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gsantiago/bula/internal/tunnel"
)

var publicURL = regexp.MustCompile(`https://[a-zA-Z0-9.-]+\.ngrok[a-zA-Z0-9.-]*`)

const startTime = 45 * time.Second

// ErrNotInstalled means the ngrok binary is not on PATH and not in the
// usual install directories. The share must not start and must not fall
// back to this Wi-Fi.
var ErrNotInstalled = errors.New("ngrok is not on PATH; install it or pick another provider")

// Config is the ngrok provider settings.
type Config struct {
	Binary string
	Domain string
}

// Tunnel runs ngrok as a child process.
type Tunnel struct {
	cfg Config

	mu        sync.Mutex
	cmd       *exec.Cmd
	publicURL string
}

// New returns an ngrok tunnel driver.
func New(cfg Config) *Tunnel {
	if cfg.Binary == "" {
		cfg.Binary = "ngrok"
	}
	return &Tunnel{cfg: cfg}
}

func (t *Tunnel) Name() string { return "ngrok" }

func (t *Tunnel) PublicURL() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.publicURL
}

func (t *Tunnel) Start(ctx context.Context, localURL string) error {
	bin, err := Look(t.cfg.Binary)
	if err != nil {
		return err
	}
	args := t.args(localURL)
	cmd := exec.CommandContext(ctx, bin, args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ngrok: %w", err)
	}

	started := make(chan result, 1)
	go t.watch(stdout, started)
	go func() { _, _ = io.Copy(io.Discard, stderr) }()

	url, err := t.wait(ctx, started)
	if err != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.cmd = cmd
	t.publicURL = url
	return nil
}

type result struct {
	url string
	err error
}

func (t *Tunnel) wait(ctx context.Context, started <-chan result) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(startTime):
		return "", errors.New("ngrok did not connect in time")
	case r := <-started:
		return r.url, r.err
	}
}

// Look returns the ngrok binary path, or ErrNotInstalled.
func Look(name string) (string, error) {
	if name == "" {
		name = "ngrok"
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	if filepath.Base(name) != name {
		return "", ErrNotInstalled
	}
	if path := tunnel.LookExtra(name, tunnel.ExtraDirs()); path != "" {
		return path, nil
	}
	return "", ErrNotInstalled
}

var errNotLoggedIn = errors.New("ngrok is not logged in. Add your authtoken with the ngrok CLI, or pick another provider")

const agentHost = "connect.ngrok-agent.com:443"

// Probe reports whether ngrok can start a share, without starting one:
// binary on PATH, authtoken present, agent host reachable.
func Probe(ctx context.Context, binary string) error {
	if _, err := Look(binary); err != nil {
		return err
	}
	if !tokenConfigured() {
		return errNotLoggedIn
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", agentHost)
	if err != nil {
		return errors.New("ngrok's agent host is not reachable")
	}
	_ = conn.Close()
	return nil
}

func tokenConfigured() bool {
	if strings.TrimSpace(os.Getenv("NGROK_AUTHTOKEN")) != "" {
		return true
	}
	for _, path := range ngrokConfigPaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if authtokenSet(data) {
			return true
		}
	}
	return false
}

func ngrokConfigPaths() []string {
	var paths []string
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		paths = append(paths, filepath.Join(xdg, "ngrok", "ngrok.yml"))
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return paths
	}
	paths = append(paths,
		filepath.Join(home, ".config", "ngrok", "ngrok.yml"),
		filepath.Join(home, ".ngrok2", "ngrok.yml"),
	)
	switch runtime.GOOS {
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			paths = append(paths, filepath.Join(local, "ngrok", "ngrok.yml"))
		} else {
			paths = append(paths, filepath.Join(home, "AppData", "Local", "ngrok", "ngrok.yml"))
		}
	case "darwin":
		paths = append(paths, filepath.Join(home, "Library", "Application Support", "ngrok", "ngrok.yml"))
	}
	return paths
}

func authtokenSet(data []byte) bool {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		rest, found := strings.CutPrefix(line, "authtoken:")
		if !found {
			continue
		}
		v := strings.Trim(strings.TrimSpace(rest), `"'`)
		if v != "" && v != "null" {
			return true
		}
	}
	return false
}

func (t *Tunnel) Stop() error {
	t.mu.Lock()
	cmd := t.cmd
	t.cmd = nil
	t.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}
	return nil
}

func (t *Tunnel) args(localURL string) []string {
	args := []string{"http", localURL, "--log", "stdout", "--log-format", "json", "--log-level", "info"}
	if t.cfg.Domain != "" {
		u := t.cfg.Domain
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			u = "https://" + u
		}
		args = append(args, "--url", u)
	}
	return args
}

func (t *Tunnel) watch(log io.Reader, started chan<- result) {
	report := func(r result) {
		select {
		case started <- r:
		default:
		}
	}
	last := "it gave no reason"
	sc := bufio.NewScanner(log)
	for sc.Scan() {
		line := sc.Text()
		if url := parseURL(line); url != "" {
			report(result{url: url})
		}
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			last = trimmed
		}
	}
	_, _ = io.Copy(io.Discard, log)
	if err := agentError(last); err != nil {
		report(result{err: err})
		return
	}
	report(result{err: fmt.Errorf("ngrok quit: %s", last)})
}

func parseURL(line string) string {
	var row map[string]any
	if json.Unmarshal([]byte(line), &row) == nil {
		for _, key := range []string{"url", "URL"} {
			s, _ := row[key].(string)
			if u := httpsURL(s); u != "" {
				return u
			}
		}
	}
	if match := publicURL.FindString(line); match != "" {
		return match
	}
	return ""
}

func httpsURL(s string) string {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	if net.ParseIP(u.Hostname()) != nil {
		return ""
	}
	return strings.TrimRight(s, "/")
}

func agentError(last string) error {
	low := strings.ToLower(last)
	if strings.Contains(low, "authtoken") || strings.Contains(low, "not logged") {
		return fmt.Errorf("ngrok is not logged in. Add your authtoken with the ngrok CLI, then try again")
	}
	if strings.Contains(low, "ERR_NGROK") {
		return fmt.Errorf("ngrok quit: %s", last)
	}
	return nil
}

// Ensure Tunnel implements tunnel.Tunnel.
var _ tunnel.Tunnel = (*Tunnel)(nil)
