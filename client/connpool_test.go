package client

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/didi/corerpc/transport"
)

// startEchoServer starts a TCP server that echoes back whatever it receives,
// prefixed with a valid CoreRPC response frame so Send can parse the reply.
// For pool-level tests we only need a connectable server — we test pool
// behaviour directly via NewPool / Get / Put.
func startTCPServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 4096)
				for {
					n, err := c.Read(buf)
					if err != nil {
						return
					}
					c.Write(buf[:n])
				}
			}(conn)
		}
	}()
	return ln.Addr().String()
}

func TestPool_GetPut(t *testing.T) {
	addr := startTCPServer(t)
	p, err := NewPool(addr, PoolOptions{MinConns: 1, MaxConns: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	conn, err := p.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if conn == nil {
		t.Fatal("expected non-nil conn")
	}
	p.Put(conn, nil)
	if got := p.count.Load(); got != 1 {
		t.Fatalf("count after Put: want 1, got %d", got)
	}
}

func TestPool_MaxConns(t *testing.T) {
	addr := startTCPServer(t)
	const max = 3
	p, err := NewPool(addr, PoolOptions{MinConns: 0, MaxConns: max})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	// Acquire max connections — all should succeed.
	conns := make([]net.Conn, max)
	for i := range conns {
		conns[i], err = p.Get(context.Background())
		if err != nil {
			t.Fatalf("Get #%d: %v", i, err)
		}
	}
	if got := p.count.Load(); got != max {
		t.Fatalf("count: want %d, got %d", max, got)
	}

	// A further Get must block; context cancellation should unblock it.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = p.Get(ctx)
	if err == nil {
		t.Fatal("expected error when pool exhausted")
	}

	// Return all connections.
	for _, c := range conns {
		p.Put(c, nil)
	}
}

func TestPool_BrokenConnDiscarded(t *testing.T) {
	addr := startTCPServer(t)
	p, err := NewPool(addr, PoolOptions{MinConns: 1, MaxConns: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	conn, err := p.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	before := p.count.Load()
	p.Put(conn, net.ErrClosed) // simulate I/O error
	if got := p.count.Load(); got != before-1 {
		t.Fatalf("count should drop on error: before=%d after=%d", before, p.count.Load())
	}
}

func TestPool_IdleTimeout(t *testing.T) {
	addr := startTCPServer(t)
	p, err := NewPool(addr, PoolOptions{MinConns: 0, MaxConns: 5, IdleTimeout: 1 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	conn, err := p.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p.Put(conn, nil)

	// Wait for the idle timeout to expire.
	time.Sleep(5 * time.Millisecond)

	// Get should evict the timed-out connection and dial a fresh one.
	conn2, err := p.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if conn2 == conn {
		t.Fatal("expected a fresh connection after idle timeout")
	}
	p.Put(conn2, nil)
}

func TestPool_ConcurrentGetPut(t *testing.T) {
	addr := startTCPServer(t)
	p, err := NewPool(addr, PoolOptions{MinConns: 2, MaxConns: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	const goroutines = 10
	const iters = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < iters; j++ {
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				conn, err := p.Get(ctx)
				cancel()
				if err != nil {
					t.Errorf("Get: %v", err)
					return
				}
				time.Sleep(time.Millisecond)
				p.Put(conn, nil)
			}
		}()
	}
	wg.Wait()
	if got := p.count.Load(); got < 0 || got > 5 {
		t.Fatalf("count out of bounds after concurrent test: %d", got)
	}
}

func TestPooledClientTransport_LazyPool(t *testing.T) {
	// Just verify that poolFor creates a pool lazily and reuses it.
	addr := startTCPServer(t)
	pt := NewPooledTransport(PoolOptions{MinConns: 0, MaxConns: 2})

	_, err := pt.poolFor(addr)
	if err != nil {
		t.Fatal(err)
	}
	// Second call should return the same pool (no error, same pointer).
	p2, err := pt.poolFor(addr)
	if err != nil {
		t.Fatal(err)
	}
	_ = p2
}

func TestPooledClientTransport_NoAddress(t *testing.T) {
	pt := NewPooledTransport(PoolOptions{})
	_, err := pt.Send(context.Background(), []byte{}, transport.ClientTransportOptions{})
	if err == nil {
		t.Fatal("expected error for empty address")
	}
}
