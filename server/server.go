// Package server implements the CoreRPC server.
//
// A Server manages one or more Services. Each Service binds a transport
// implementation to a set of registered method handlers.
package server

import (
	"context"
	"fmt"
	"sync"
)

// Server manages multiple services.
type Server struct {
	mu       sync.Mutex
	services []*Service
}

func New() *Server {
	return &Server{}
}

// Register adds a Service to the server.
func (s *Server) Register(svc *Service) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.services = append(s.services, svc)
}

// Serve starts all registered services and blocks until ctx is cancelled
// or the first service returns an error.
func (s *Server) Serve(ctx context.Context) error {
	s.mu.Lock()
	svcs := make([]*Service, len(s.services))
	copy(svcs, s.services)
	s.mu.Unlock()

	if len(svcs) == 0 {
		return fmt.Errorf("server: no services registered")
	}

	errCh := make(chan error, len(svcs))
	for _, svc := range svcs {
		svc := svc
		go func() {
			errCh <- svc.Serve(ctx)
		}()
	}

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		return nil
	}
}
