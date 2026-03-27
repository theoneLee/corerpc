package transport

import (
	"context"
	"net"
)

// ServerTransportOptions holds options for server-side transport.
type ServerTransportOptions struct {
	Address     string
	Handler     Handler
	WorkerCount int          // used by pool and reactor transports
	Listener    net.Listener // if non-nil, skip net.Listen and use this directly
}

// ClientTransportOptions holds options for client-side transport.
type ClientTransportOptions struct {
	Address string
}

// Handler is called by the transport to process a raw request payload.
// It returns the raw response payload.
type Handler func(ctx context.Context, req []byte) ([]byte, error)

// ServerTransport listens and serves incoming connections.
type ServerTransport interface {
	ListenAndServe(ctx context.Context, opts ServerTransportOptions) error
}

// ClientTransport sends a request and returns the response.
type ClientTransport interface {
	Send(ctx context.Context, req []byte, opts ClientTransportOptions) ([]byte, error)
}
