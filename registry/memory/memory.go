// Package memory provides an in-memory Registry and Selector implementation.
package memory

import (
	"math/rand"
	"sync"

	"github.com/didi/corerpc/registry"
)

// Registry is a thread-safe in-memory registry that also implements Selector.
type Registry struct {
	mu       sync.RWMutex
	services map[string][]registry.ServiceInfo
}

func New() *Registry {
	return &Registry{services: make(map[string][]registry.ServiceInfo)}
}

func (r *Registry) Register(info registry.ServiceInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.services[info.Name] = append(r.services[info.Name], info)
	return nil
}

func (r *Registry) Deregister(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.services, name)
	return nil
}

// Select picks a random instance from all registered instances for serviceName.
func (r *Registry) Select(serviceName string) (*registry.ServiceInfo, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	instances, ok := r.services[serviceName]
	if !ok || len(instances) == 0 {
		return nil, registry.ErrNotFound
	}
	info := instances[rand.Intn(len(instances))]
	return &info, nil
}
