// Package registry defines the service registration and discovery interfaces.
package registry

import "errors"

// ServiceInfo holds metadata about a service instance.
type ServiceInfo struct {
	Name    string // logical service name
	Address string // host:port
	Meta    map[string]string
}

// Registry manages service registration.
type Registry interface {
	Register(info ServiceInfo) error
	Deregister(name string) error
}

// Selector picks a service instance by name.
type Selector interface {
	Select(serviceName string) (*ServiceInfo, error)
}

var ErrNotFound = errors.New("registry: service not found")
