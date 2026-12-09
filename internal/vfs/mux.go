package vfs

import (
	"context"
	"strings"
)

// Mux routes each location to a provider: a location equal to a route key
// (ignoring case) or below it goes to the route's provider, everything else
// to Default. Optional interfaces (Watcher, SubdirProber) are passed on;
// a provider without one answers ErrUnsupported.
type Mux struct {
	Default Provider
	Routes  map[string]Provider
}

var (
	_ Provider     = Mux{}
	_ Watcher      = Mux{}
	_ SubdirProber = Mux{}
)

// For returns the provider for dir.
func (m Mux) For(dir string) Provider {
	for key, p := range m.Routes {
		if len(dir) >= len(key) && strings.EqualFold(dir[:len(key)], key) &&
			(len(dir) == len(key) || dir[len(key)] == '\\' || dir[len(key)] == '/') {
			return p
		}
	}
	return m.Default
}

func (m Mux) List(ctx context.Context, dir string, out func([]Entry)) error {
	return m.For(dir).List(ctx, dir, out)
}

func (m Mux) Stat(dir, name string) (Entry, error) {
	return m.For(dir).Stat(dir, name)
}

func (m Mux) Watch(ctx context.Context, dir string, out func(Changes)) error {
	if w, ok := m.For(dir).(Watcher); ok {
		return w.Watch(ctx, dir, out)
	}
	return ErrUnsupported
}

func (m Mux) HasSubdirs(ctx context.Context, dir string) (bool, error) {
	if p, ok := m.For(dir).(SubdirProber); ok {
		return p.HasSubdirs(ctx, dir)
	}
	return false, ErrUnsupported
}
