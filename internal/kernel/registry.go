package kernel

import (
	"github.com/orbishub/orbishub/internal/kernel/singbox"
	"github.com/orbishub/orbishub/internal/kernel/xray"
	"slices"
	"sync"
)

type Registry struct {
	mu       sync.RWMutex
	adapters map[string]Adapter
}

func NewRegistry() *Registry {
	r := &Registry{}
	r.Register(singbox.New())
	r.Register(xray.New())
	return r
}

var Default = NewRegistry()

func (r *Registry) Register(a Adapter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.adapters == nil {
		r.adapters = map[string]Adapter{}
	}
	r.adapters[a.Type()] = a
}
func (r *Registry) Get(t string) (Adapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.adapters[t]
	return a, ok
}
func (r *Registry) Capabilities() []Capabilities {
	r.mu.RLock()
	defer r.mu.RUnlock()
	keys := []string{}
	for k := range r.adapters {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := []Capabilities{}
	for _, k := range keys {
		out = append(out, r.adapters[k].Capabilities())
	}
	return out
}
