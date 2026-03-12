package client

import (
	"github.com/didi/corerpc/filter"
	"github.com/didi/corerpc/registry"
	"github.com/didi/corerpc/transport"
)

// Options holds client configuration.
type Options struct {
	ServiceName string
	Selector    registry.Selector
	Transport   transport.ClientTransport
	Filters     []filter.Filter
}

// Option is a functional option for the client.
type Option func(*Options)

// WithServiceName sets the target service name for discovery.
func WithServiceName(name string) Option {
	return func(o *Options) { o.ServiceName = name }
}

// WithSelector sets the selector used for service discovery.
func WithSelector(sel registry.Selector) Option {
	return func(o *Options) { o.Selector = sel }
}

// WithTransport sets the client transport.
func WithTransport(t transport.ClientTransport) Option {
	return func(o *Options) { o.Transport = t }
}

// WithFilters appends filters to the client filter chain.
func WithFilters(filters ...filter.Filter) Option {
	return func(o *Options) { o.Filters = append(o.Filters, filters...) }
}
