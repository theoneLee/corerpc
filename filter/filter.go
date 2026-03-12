// Package filter defines the middleware/interceptor interface and chain.
package filter

import "context"

// Handler is the final (or next) function in the chain.
type Handler func(ctx context.Context, req interface{}) (interface{}, error)

// Filter is a single interceptor in the chain.
type Filter interface {
	Handle(ctx context.Context, req interface{}, next Handler) (interface{}, error)
}

// FilterFunc is a function that implements Filter.
type FilterFunc func(ctx context.Context, req interface{}, next Handler) (interface{}, error)

func (f FilterFunc) Handle(ctx context.Context, req interface{}, next Handler) (interface{}, error) {
	return f(ctx, req, next)
}

// Chain builds a Handler from a slice of Filters and a terminal Handler.
func Chain(filters []Filter, final Handler) Handler {
	if len(filters) == 0 {
		return final
	}
	// Build from the end so the first filter is outermost.
	h := final
	for i := len(filters) - 1; i >= 0; i-- {
		f := filters[i]
		next := h
		h = func(ctx context.Context, req interface{}) (interface{}, error) {
			return f.Handle(ctx, req, next)
		}
	}
	return h
}
