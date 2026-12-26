package ui

import (
	"context"
	"errors"
	"time"

	"github.com/gsantiago/bulla/internal/config"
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
}

// Settings reads config.json and whether each reach path is usable.
func (s *HostService) Settings() (SettingsView, error) {
	cfg, err := config.Load(s.paths)
	if err != nil {
		return SettingsView{}, err
	}
	s.mu.Lock()
	s.cfg = cfg
	sharing := s.session != nil
	s.mu.Unlock()
	acc := cloudflare.AccountStatus(cfg.Providers.Cloudflare.Binary)
	return SettingsView{
		File:        cfg,
		Path:        s.paths.ConfigFile(),
		Ingress:     s.paths.TunnelYAML(),
		Sharing:     sharing,
		Cloudflared: acc,
		Interfaces:  host.NetworkInterfaces(),
		Reach:       probeAll(cfg, acc),
	}, nil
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
