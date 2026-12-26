package tunnel

import (
	"context"
	"testing"
)

type stub struct{}

func (stub) Start(context.Context, string) error { return nil }
func (stub) Stop() error                         { return nil }
func (stub) PublicURL() string                   { return "https://example.test" }
func (stub) Name() string                        { return "stub" }

func TestRegistrySwitchProvider(t *testing.T) {
	r := NewRegistry()
	r.Register("stub", func() (Tunnel, error) { return stub{}, nil })
	got, err := r.Open("stub")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name() != "stub" {
		t.Fatalf("name %s", got.Name())
	}
	if _, err := r.Open("missing"); err == nil {
		t.Fatal("expected unknown provider")
	}
}
