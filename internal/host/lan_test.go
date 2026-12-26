package host

import (
	"testing"

	"github.com/gsantiago/bulla/internal/config"
)

func TestPickLAN(t *testing.T) {
	tests := []struct {
		name       string
		candidates []string
		outbound   string
		want       string
	}{
		{"default route", []string{"172.17.0.1", "192.168.1.5"}, "192.168.1.5", "192.168.1.5"},
		{"vpn owns default route", []string{"192.168.1.5"}, "10.8.0.2", "192.168.1.5"},
		{"no lan", nil, "10.8.0.2", loopbackIP},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pickLAN(tt.candidates, tt.outbound); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestProbeLANMissingInterface(t *testing.T) {
	if err := ProbeLAN(config.Network{Interface: "not-a-nic"}); err == nil {
		t.Fatal("missing interface probed ok")
	}
}

func TestTunnelOriginStaysOnLoopback(t *testing.T) {
	if got := originIP(false, config.Network{}); got != loopbackIP {
		t.Fatalf("tunnel origin binds %s", got)
	}
}

func TestLocalOriginUsesNamedInterface(t *testing.T) {
	nics := NetworkInterfaces()
	if len(nics) == 0 {
		t.Skip("no private LAN address")
	}
	got := originIP(true, config.Network{Interface: nics[0].Name})
	if got != nics[0].IP {
		t.Fatalf("got %s, want %s", got, nics[0].IP)
	}
}
