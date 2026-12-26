package tunnel

import (
	"context"
	"fmt"
)

// Tunnel exposes a local origin through a provider.
type Tunnel interface {
	Start(ctx context.Context, localURL string) error
	Stop() error
	PublicURL() string
	Name() string
}

// Factory builds a tunnel from provider settings.
type Factory func() (Tunnel, error)

// Registry maps provider names to factories.
type Registry struct {
	factories map[string]Factory
}

// NewRegistry returns an empty provider registry.
func NewRegistry() *Registry {
	return &Registry{factories: make(map[string]Factory)}
}

// Register adds a provider.
func (r *Registry) Register(name string, factory Factory) {
	r.factories[name] = factory
}

// Open constructs the named provider.
func (r *Registry) Open(name string) (Tunnel, error) {
	factory, ok := r.factories[name]
	if !ok {
		return nil, fmt.Errorf("unknown tunnel provider %q", name)
	}
	return factory()
}
