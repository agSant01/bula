package ui

import (
	"context"
	"errors"
	"time"

	"github.com/gsantiago/bulla/internal/auth"
	"github.com/gsantiago/bulla/internal/config"
	bcrypto "github.com/gsantiago/bulla/internal/crypto"
	"github.com/gsantiago/bulla/internal/host"
	"github.com/gsantiago/bulla/internal/tunnel/cloudflare"
)

// SettingsView is the settings screen: the config file plus cloudflared login.
type SettingsView struct {
	File        config.File        `json:"file"`
	Path        string             `json:"path"`
	Ingress     string             `json:"ingress"`
	Sharing     bool               `json:"sharing"`
	Cloudflared cloudflare.Account `json:"cloudflared"`
	Interfaces  []host.NIC         `json:"interfaces"`
	Reach       ReachMap           `json:"reach"`
	Identity    IdentityView       `json:"identity"`
}

// IdentityView is this computer's ML-DSA identity. It is not a login.
type IdentityView struct {
	Name                string `json:"name"`
	Fingerprint         string `json:"fingerprint"`
	PreviousFingerprint string `json:"previousFingerprint,omitempty"`
	PreviousUntil       int64  `json:"previousUntil,omitempty"`
}

func (s *HostService) settingsView(cfg config.File, acc cloudflare.Account, reach ReachMap) SettingsView {
	s.mu.Lock()
	sharing := s.session != nil
	s.mu.Unlock()
	return SettingsView{
		File:        cfg,
		Path:        s.paths.ConfigFile(),
		Ingress:     s.paths.TunnelYAML(),
		Sharing:     sharing,
		Cloudflared: acc,
		Interfaces:  host.NetworkInterfaces(),
		Reach:       reach,
		Identity:    s.identityView(),
	}
}

func (s *HostService) identityView() IdentityView {
	name, err := auth.LoadOrCreateInstance(s.paths.Data)
	if err != nil {
		return IdentityView{}
	}
	id, err := bcrypto.LoadNamedIdentity(s.paths.Data, name)
	if err != nil {
		return IdentityView{Name: name}
	}
	view := IdentityView{Name: id.Name, Fingerprint: id.Fingerprint(), PreviousFingerprint: id.PreviousFingerprint()}
	if until := id.PreviousUntil(); !until.IsZero() {
		view.PreviousUntil = until.Unix()
	}
	return view
}

// MachineIdentity is this computer's ML-DSA identity. It is not a login.
func (s *HostService) MachineIdentity() (IdentityView, error) {
	name, err := auth.LoadOrCreateInstance(s.paths.Data)
	if err != nil {
		return IdentityView{}, err
	}
	id, err := bcrypto.LoadNamedIdentity(s.paths.Data, name)
	if err != nil {
		return IdentityView{}, err
	}
	view := IdentityView{Name: id.Name, Fingerprint: id.Fingerprint(), PreviousFingerprint: id.PreviousFingerprint()}
	if until := id.PreviousUntil(); !until.IsZero() {
		view.PreviousUntil = until.Unix()
	}
	return view, nil
}

// RotateIdentity generates a new ML-DSA key and cert. A live share keeps the
// identity it started with until it stops. After the overlap, old fingerprints
// stop matching.
func (s *HostService) RotateIdentity() (IdentityView, error) {
	name, err := auth.LoadOrCreateInstance(s.paths.Data)
	if err != nil {
		return IdentityView{}, err
	}
	id, err := bcrypto.RotateIdentity(s.paths.Data, name)
	if err != nil {
		return IdentityView{}, err
	}
	view := IdentityView{Name: id.Name, Fingerprint: id.Fingerprint(), PreviousFingerprint: id.PreviousFingerprint()}
	if until := id.PreviousUntil(); !until.IsZero() {
		view.PreviousUntil = until.Unix()
	}
	return view, nil
}

// Settings reads config.json without probing reach. Cached cloudflared and
// reach values are included when SettingsReach has already run.
func (s *HostService) Settings() (SettingsView, error) {
	cfg, err := config.Load(s.paths)
	if err != nil {
		return SettingsView{}, err
	}
	s.mu.Lock()
	s.cfg = cfg
	acc := s.reachAcc
	reach := s.reachMap
	s.mu.Unlock()
	return s.settingsView(cfg, acc, reach), nil
}

// SettingsReach probes each provider and cloudflared login, then caches
// the result for Settings.
func (s *HostService) SettingsReach() (SettingsView, error) {
	cfg, err := config.Load(s.paths)
	if err != nil {
		return SettingsView{}, err
	}
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	acc := cloudflare.AccountStatus(cfg.Providers.Cloudflare.Binary)
	reach := probeAll(cfg, acc)
	s.mu.Lock()
	s.reachAcc = acc
	s.reachMap = reach
	s.mu.Unlock()
	return s.settingsView(cfg, acc, reach), nil
}

// TestReach probes one provider without starting a share. cfg is the form
// on screen, so unsaved helper and binary values are what get tested.
func (s *HostService) TestReach(provider string, cfg config.File) ReachProbe {
	cfg = cfg.Normalized()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return probeOne(ctx, provider, cfg)
}

// SaveSettings writes config.json. A live share keeps its current tunnel
// until the next start.
func (s *HostService) SaveSettings(cfg config.File) error {
	cfg = cfg.Normalized()
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := config.Save(s.paths, cfg); err != nil {
		return err
	}
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	return nil
}

// LoginCloudflared opens the cloudflared login browser and waits until it finishes.
func (s *HostService) LoginCloudflared() error {
	s.mu.Lock()
	bin := s.cfg.Providers.Cloudflare.Binary
	s.mu.Unlock()
	return cloudflare.Login(context.Background(), bin)
}

func namedTunnelReady(cfg config.File) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if cfg.Provider != config.ProviderCloudflare || cfg.Providers.Cloudflare.Mode != "named" {
		return nil
	}
	acc := cloudflare.AccountStatus(cfg.Providers.Cloudflare.Binary)
	if acc.LoggedIn {
		return nil
	}
	if acc.Detail != "" {
		return errors.New(acc.Detail)
	}
	return cloudflare.ErrNotLoggedIn
}
