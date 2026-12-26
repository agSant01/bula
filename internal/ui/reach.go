package ui

import (
	"context"
	"sync"
	"time"

	"github.com/gsantiago/bulla/internal/config"
	"github.com/gsantiago/bulla/internal/host"
	"github.com/gsantiago/bulla/internal/tunnel/cloudflare"
	"github.com/gsantiago/bulla/internal/tunnel/ngrok"
	"github.com/gsantiago/bulla/internal/wormhole"
)

const probeWait = 2 * time.Second

// ReachProbe is whether a reach path can be used without starting a share.
type ReachProbe struct {
	Ok     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// ReachMap is the four Send-screen providers.
type ReachMap struct {
	Cloudflare ReachProbe `json:"cloudflare"`
	P2P        ReachProbe `json:"p2p"`
	Wormhole   ReachProbe `json:"wormhole"`
	Ngrok      ReachProbe `json:"ngrok"`
}

func probeAll(cfg config.File, acc cloudflare.Account) ReachMap {
	ctx, cancel := context.WithTimeout(context.Background(), probeWait)
	defer cancel()
	var out ReachMap
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		mode := cfg.Providers.Cloudflare.Mode
		err := cloudflare.Ready(acc, mode)
		if mode == "named" {
			out.Cloudflare = asProbe(err, "cloudflared is logged in")
			return
		}
		out.Cloudflare = asProbe(err, "cloudflared is installed")
	}()
	go func() {
		defer wg.Done()
		out.P2P = probeOne(ctx, config.ProviderP2P, cfg)
	}()
	go func() {
		defer wg.Done()
		out.Wormhole = probeOne(ctx, config.ProviderWormhole, cfg)
	}()
	go func() {
		defer wg.Done()
		out.Ngrok = probeOne(ctx, config.ProviderNgrok, cfg)
	}()
	wg.Wait()
	return out
}

func probeOne(ctx context.Context, provider string, cfg config.File) ReachProbe {
	switch provider {
	case config.ProviderCloudflare:
		mode := cfg.Providers.Cloudflare.Mode
		err := cloudflare.Probe(cfg.Providers.Cloudflare.Binary, mode)
		if mode == "named" {
			return asProbe(err, "cloudflared is logged in")
		}
		return asProbe(err, "cloudflared is installed")
	case config.ProviderP2P:
		return asProbe(host.ProbeLAN(cfg.Network), "this Wi-Fi is up")
	case config.ProviderWormhole:
		return asProbe(wormhole.Probe(ctx, cfg.Providers.Wormhole.Helper), "the Magic Wormhole helper answered")
	case config.ProviderNgrok:
		return asProbe(ngrok.Probe(ctx, cfg.Providers.Ngrok.Binary), "ngrok is installed and logged in")
	default:
		return ReachProbe{Detail: "unknown provider"}
	}
}

func asProbe(err error, ok string) ReachProbe {
	if err != nil {
		return ReachProbe{Detail: err.Error()}
	}
	return ReachProbe{Ok: true, Detail: ok}
}
