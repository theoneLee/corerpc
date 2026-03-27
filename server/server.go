// Package server implements the CoreRPC server.
//
// A Server manages one or more Services. Each Service binds a transport
// implementation to a set of registered method handlers.
package server

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// drainTimeout is the maximum time the parent process waits for in-flight
// requests to complete during a hot restart before forcing exit.
const drainTimeout = 30 * time.Second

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

// ServeWithRestart starts all services and handles SIGUSR2 for hot restart.
//
// On SIGUSR2:
//  1. A child process is forked, inheriting all bound listeners via fd passing.
//  2. The parent cancels its context (stops accepting new connections).
//  3. The parent drains in-flight requests, then exits cleanly.
//
// Note: hot restart is not supported with the reactor transport (epoll/kqueue
// fds cannot be inherited across exec). Use goroutine or pool transport.
func (s *Server) ServeWithRestart(ctx context.Context) error {
	s.mu.Lock()
	svcs := make([]*Service, len(s.services))
	copy(svcs, s.services)
	s.mu.Unlock()

	if len(svcs) == 0 {
		return fmt.Errorf("server: no services registered")
	}

	// Restore or bind listeners for every service.
	// For each service, check for inherited fds first (child process path).
	type svcListeners struct {
		rpc  net.Listener
		http net.Listener
	}
	allListeners := make([]svcListeners, len(svcs))

	for i, svc := range svcs {
		rpcKey := svc.desc.ServiceName
		httpKey := svc.desc.ServiceName + "_HTTP"

		rpcLn, err := inheritedListener(rpcKey)
		if err != nil {
			return err
		}
		httpLn, err := inheritedListener(httpKey)
		if err != nil {
			return err
		}
		allListeners[i] = svcListeners{rpc: rpcLn, http: httpLn}
	}

	servCtx, cancelServ := context.WithCancel(ctx)
	defer cancelServ()

	errCh := make(chan error, len(svcs))
	for i, svc := range svcs {
		svc := svc
		lns := allListeners[i]
		go func() {
			errCh <- svc.serveWithListeners(servCtx, lns.rpc, lns.http)
		}()
	}

	// Listen for SIGUSR2 (hot restart signal).
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGUSR2)
	defer signal.Stop(sigCh)

	select {
	case err := <-errCh:
		return err

	case <-ctx.Done():
		return nil

	case <-sigCh:
		log.Println("[corerpc] received SIGUSR2, starting hot restart")

		// Build the listeners map for the child.
		listeners := make(map[string]net.Listener)
		for _, svc := range svcs {
			if ln := svc.Listener(); ln != nil {
				listeners[svc.desc.ServiceName] = ln
			}
			if ln := svc.HTTPListener(); ln != nil {
				listeners[svc.desc.ServiceName+"_HTTP"] = ln
			}
		}

		if err := forkChild(listeners); err != nil {
			log.Printf("[corerpc] hot restart fork failed: %v", err)
			// Continue serving; don't exit on fork failure.
			// Re-enter the select loop is not straightforward, so return error.
			return err
		}

		log.Println("[corerpc] child started, draining in-flight requests")
		// Stop accepting new connections.
		cancelServ()

		// Wait for in-flight requests with a timeout to avoid the parent
		// blocking indefinitely if a handler is stuck (e.g. long-lived stream).
		drainDone := make(chan struct{})
		go func() {
			for _, svc := range svcs {
				svc.DrainWait()
			}
			close(drainDone)
		}()

		drainCtx, drainCancel := context.WithTimeout(context.Background(), drainTimeout)
		defer drainCancel()

		select {
		case <-drainDone:
			log.Println("[corerpc] graceful shutdown done, exiting")
		case <-drainCtx.Done():
			log.Printf("[corerpc] drain timeout (%s) exceeded, forcing exit", drainTimeout)
		}
		os.Exit(0)
		return nil
	}
}
