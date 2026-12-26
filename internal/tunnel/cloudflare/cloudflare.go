package cloudflare

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gsantiago/bulla/internal/tunnel"
)

var quickURL = regexp.MustCompile(`https://[a-zA-Z0-9.-]+\.trycloudflare\.com`)

// connected is logged once the tunnel can carry traffic. A quick tunnel logs
// its URL a few seconds earlier, when the address still answers with an error.
const connected = "Registered tunnel connection"

const startTime = 45 * time.Second

// Config is the Cloudflare provider configuration.
type Config struct {
	Mode        string
	Name        string
	Hostname    string
	Binary      string
	IngressFile string // lasting named-tunnel YAML; rewritten each start
}

// Tunnel runs cloudflared as a child process.
type Tunnel struct {
	cfg       Config
	published func(ctx context.Context, host string) bool
	zone      func() (string, error)

	mu         sync.Mutex
	cmd        *exec.Cmd
	publicURL  string
	configPath string
}

// New returns a Cloudflare tunnel driver.
func New(cfg Config) *Tunnel {
	if cfg.Binary == "" {
		cfg.Binary = "cloudflared"
	}
	if cfg.Mode == "" {
		cfg.Mode = "quick"
	}
	return &Tunnel{cfg: cfg, published: published, zone: originZoneName}
}

func (t *Tunnel) Name() string { return "cloudflare" }

func (t *Tunnel) PublicURL() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.publicURL
}

func (t *Tunnel) Start(ctx context.Context, localURL string) error {
	if t.cfg.Mode == "named" {
		if err := t.ensureNamed(); err != nil {
			return err
		}
	}
	args, err := t.args(localURL)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, findBinary(t.cfg.Binary, installDirs), args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start cloudflared: %w", err)
	}

	started := make(chan result, 1)
	go t.watch(stderr, started)
	go func() { _, _ = io.Copy(io.Discard, stdout) }()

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

// result is how starting cloudflared ended.
type result struct {
	url string
	err error
}

func (t *Tunnel) wait(ctx context.Context, started <-chan result) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(startTime):
		return "", errors.New("cloudflared did not connect in time")
	case r := <-started:
		if r.err != nil {
			return "", r.err
		}
		if t.cfg.Mode == "quick" && !t.published(ctx, strings.TrimPrefix(r.url, "https://")) {
			return "", fmt.Errorf("%w: it started the tunnel but did not publish its address", tunnel.ErrBusy)
		}
		return r.url, nil
	}
}

// installDirs are where Homebrew and Cloudflare's installer put cloudflared. An
// app opened from Finder does not have them in its PATH.
var installDirs = []string{"/opt/homebrew/bin", "/usr/local/bin"}

// findBinary returns name unchanged when it is nowhere, so that starting it
// reports the usual error.
func findBinary(name string, dirs []string) string {
	if _, err := exec.LookPath(name); err == nil || filepath.Base(name) != name {
		return name
	}
	for _, dir := range dirs {
		if path, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return path
		}
	}
	return name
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

func (t *Tunnel) args(localURL string) ([]string, error) {
	switch t.cfg.Mode {
	case "quick":
		args := []string{"tunnel", "--url", localURL, "--no-autoupdate"}
		if len(localURL) >= 8 && localURL[:8] == "https://" {
			args = append(args, "--no-tls-verify")
		}
		return args, nil
	case "named":
		if t.cfg.Hostname == "" {
			return nil, fmt.Errorf("cloudflare named tunnel requires hostname")
		}
		path, err := t.writeNamedConfig(localURL)
		if err != nil {
			return nil, err
		}
		t.configPath = path
		return []string{"tunnel", "--config", path, "--no-autoupdate", "run", t.namedName()}, nil
	default:
		return nil, fmt.Errorf("unknown cloudflare mode %q", t.cfg.Mode)
	}
}

// watch reports the public URL once the tunnel is connected, or why cloudflared
// quit before that. It keeps reading so that cloudflared never blocks on a full
// log pipe.
func (t *Tunnel) watch(log io.Reader, started chan<- result) {
	report := func(r result) {
		select {
		case started <- r:
		default:
		}
	}
	last := "it gave no reason"
	url := ""
	if t.cfg.Mode == "named" {
		url = "https://" + t.cfg.Hostname
	}
	sc := bufio.NewScanner(log)
	for sc.Scan() {
		if match := quickURL.FindString(sc.Text()); url == "" && match != "" {
			url = match
		}
		if url != "" && strings.Contains(sc.Text(), connected) {
			report(result{url: url})
		}
		if line := strings.TrimSpace(sc.Text()); line != "" {
			last = line
		}
	}
	_, _ = io.Copy(io.Discard, log)
	if strings.Contains(last, "status 429") {
		report(result{err: fmt.Errorf("%w: it refused a new quick tunnel (status 429)", tunnel.ErrBusy)})
		return
	}
	report(result{err: fmt.Errorf("cloudflared quit: %s", last)})
}
