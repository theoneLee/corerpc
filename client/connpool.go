package client

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/didi/corerpc/codec"
	"github.com/didi/corerpc/transport"
)

// PoolOptions configures a connection pool.
//
// Teaching note — why these four knobs?
//
//	MinConns: pre-building connections hides dial latency from the first
//	burst of requests. At startup the pool is already warm.
//
//	MaxConns: without a cap, a thundering herd opens O(N) TCP connections
//	simultaneously. The cap converts unbounded parallelism into bounded
//	waiting — a much safer failure mode.
//
//	IdleTimeout: TCP connections left idle for too long are silently killed
//	by NATs, load balancers, and server-side keepalive timers. Discarding
//	connections proactively avoids handing callers a half-closed socket.
//
//	DialTimeout: a dial that blocks forever stalls the entire call. We always
//	bound it independently from the outer request deadline so a misconfigured
//	server can't exhaust the pool by refusing to complete the TCP handshake.
type PoolOptions struct {
	MinConns    int           // pre-built connections at startup (default 2)
	MaxConns    int           // hard cap on total live connections (default 10)
	IdleTimeout time.Duration // max idle duration before discard (default 30s)
	DialTimeout time.Duration // per-dial deadline (default 5s)
}

func (o *PoolOptions) withDefaults() PoolOptions {
	out := *o
	if out.MinConns <= 0 {
		out.MinConns = 2
	}
	if out.MaxConns <= 0 {
		out.MaxConns = 10
	}
	if out.IdleTimeout <= 0 {
		out.IdleTimeout = 30 * time.Second
	}
	if out.DialTimeout <= 0 {
		out.DialTimeout = 5 * time.Second
	}
	return out
}

// idleConn wraps a net.Conn with the timestamp of the last time it was
// returned to the pool. This enables passive idle-timeout eviction:
// no background goroutine needed — we simply check the age at Get time.
type idleConn struct {
	net.Conn
	lastUsed time.Time
}

// Pool manages a bounded set of TCP connections to a single address.
//
// # Concurrency model
//
// The idle-connection store is a *buffered channel* of *idleConn pointers.
// Using a channel instead of a mutex-protected slice is idiomatic Go:
//
//   - Sending a connection back to the channel is equivalent to "releasing"
//     ownership of that connection to the pool.
//   - Receiving a connection from the channel is equivalent to "acquiring"
//     exclusive ownership — no other goroutine can use it simultaneously.
//
// The channel itself IS the synchronisation primitive; there is no additional
// lock around the idle-connection list.
//
// The total live-connection count (idle + in-use) is tracked with an
// atomic.Int32 rather than a mutex, so incrementing the count and taking from
// the channel are independent operations. A brief window exists where count
// is incremented before the new connection is actually dialled; Get handles
// this by decrementing if the dial fails.
type Pool struct {
	addr  string
	opts  PoolOptions
	conns chan *idleConn // buffered channel; capacity == MaxConns

	// count tracks total live connections (idle + in-use).
	// Using atomic avoids holding a mutex while also holding the channel,
	// which would invite deadlocks.
	count atomic.Int32
}

// NewPool creates a pool and pre-dials MinConns connections.
// Returns an error if any of the initial dials fail (all opened conns are
// closed before returning).
func NewPool(addr string, opts PoolOptions) (*Pool, error) {
	opts = opts.withDefaults()
	p := &Pool{
		addr:  addr,
		opts:  opts,
		conns: make(chan *idleConn, opts.MaxConns),
	}
	for i := 0; i < opts.MinConns; i++ {
		conn, err := p.dial(context.Background())
		if err != nil {
			// Roll back: close all connections opened so far.
			close(p.conns)
			for ic := range p.conns {
				ic.Close()
			}
			return nil, fmt.Errorf("connpool: pre-dial %s: %w", addr, err)
		}
		p.conns <- &idleConn{Conn: conn, lastUsed: time.Now()}
		p.count.Add(1)
	}
	return p, nil
}

// Get acquires a connection from the pool.
//
// Three-way select logic:
//
//  1. Fast path — an idle connection is already in the channel. Use it if
//     it hasn't timed out; otherwise close it and dial a fresh one.
//
//  2. New-connection path — the channel is empty but we're under MaxConns.
//     Increment count first (reserves the slot), then dial. If the dial
//     fails, decrement count to release the reservation.
//
//  3. Wait path — pool is exhausted. Block until either a connection is
//     returned by another goroutine, or ctx is cancelled.
func (p *Pool) Get(ctx context.Context) (net.Conn, error) {
	// Fast path: try a non-blocking receive first.
	select {
	case ic := <-p.conns:
		if time.Since(ic.lastUsed) > p.opts.IdleTimeout {
			// Connection is too old. Discard it and dial a fresh one in its place.
			ic.Close()
			p.count.Add(-1)
			return p.dial(ctx)
		}
		return ic.Conn, nil
	default:
	}

	// No idle connection. Can we open a new one?
	for {
		cur := p.count.Load()
		if cur >= int32(p.opts.MaxConns) {
			break // pool exhausted; fall through to wait path
		}
		if p.count.CompareAndSwap(cur, cur+1) {
			// Slot reserved. Dial now.
			conn, err := p.dial(ctx)
			if err != nil {
				p.count.Add(-1) // release reservation
				return nil, err
			}
			return conn, nil
		}
		// CAS lost — another goroutine changed count; retry.
	}

	// Wait path: pool is at MaxConns. Block until a connection is returned
	// or the caller's context expires.
	select {
	case ic := <-p.conns:
		if time.Since(ic.lastUsed) > p.opts.IdleTimeout {
			ic.Close()
			p.count.Add(-1)
			// Try to dial a replacement while still "owning" the slot.
			return p.dial(ctx)
		}
		return ic.Conn, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("connpool: wait for connection to %s: %w", p.addr, ctx.Err())
	}
}

// Put returns conn to the pool after use.
//
// If sendErr is non-nil the connection is considered broken and is closed
// rather than recycled. A broken connection should never go back into the
// pool — the next caller would receive a half-closed socket.
//
// Even for healthy connections, Put does a non-blocking send to the channel.
// If the channel is full (which shouldn't happen under normal operation but
// can occur during shutdown races), we close the surplus connection rather
// than blocking the caller. Blocking here would invert the expected latency
// contract: Put should be fast.
func (p *Pool) Put(conn net.Conn, sendErr error) {
	if sendErr != nil {
		conn.Close()
		p.count.Add(-1)
		return
	}

	ic := &idleConn{Conn: conn, lastUsed: time.Now()}
	select {
	case p.conns <- ic:
		// Successfully returned to pool.
	default:
		// Channel is full — discard the surplus connection.
		conn.Close()
		p.count.Add(-1)
	}
}

// Close drains and closes all idle connections in the pool.
// In-use connections are not affected; callers must finish and discard them.
func (p *Pool) Close() error {
	for {
		select {
		case ic := <-p.conns:
			ic.Close()
			p.count.Add(-1)
		default:
			return nil
		}
	}
}

// dial opens a new TCP connection with DialTimeout applied independently from
// the caller's context. This prevents a slow TCP handshake from consuming the
// entire request budget before a single byte is sent.
func (p *Pool) dial(ctx context.Context) (net.Conn, error) {
	dialCtx, cancel := context.WithTimeout(ctx, p.opts.DialTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(dialCtx, "tcp", p.addr)
	if err != nil {
		return nil, fmt.Errorf("connpool: dial %s: %w", p.addr, err)
	}
	return conn, nil
}

// PooledClientTransport implements transport.ClientTransport using per-address
// connection pools. Pools are created lazily on first use and are safe for
// concurrent access.
//
// Use NewPooledTransport and inject via client.WithTransport:
//
//	cl := client.New(
//		client.WithTransport(client.NewPooledTransport(client.PoolOptions{
//			MaxConns:    20,
//			IdleTimeout: time.Minute,
//		})),
//	)
type PooledClientTransport struct {
	opts  PoolOptions
	pools sync.Map // map[string]*Pool — keyed by address
}

// NewPooledTransport creates a PooledClientTransport with the given options.
func NewPooledTransport(opts PoolOptions) *PooledClientTransport {
	return &PooledClientTransport{opts: opts}
}

// Send acquires a connection from the address-specific pool, writes the
// request frame, reads the response frame, and returns the connection to
// the pool. The connection is discarded (not returned) on any I/O error.
func (t *PooledClientTransport) Send(ctx context.Context, req []byte, opts transport.ClientTransportOptions) ([]byte, error) {
	if opts.Address == "" {
		return nil, fmt.Errorf("connpool transport: no address")
	}

	pool, err := t.poolFor(opts.Address)
	if err != nil {
		return nil, err
	}

	conn, err := pool.Get(ctx)
	if err != nil {
		return nil, err
	}

	// Apply the caller's context deadline to the socket so that a stalled
	// server doesn't block Get's caller indefinitely.
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl) //nolint:errcheck
	}

	_, writeErr := conn.Write(req)
	if writeErr != nil {
		pool.Put(conn, writeErr)
		return nil, fmt.Errorf("connpool transport: write: %w", writeErr)
	}

	msg, readErr := codec.DefaultFrameCodec.ReadFrame(conn)
	if readErr != nil {
		pool.Put(conn, readErr)
		return nil, fmt.Errorf("connpool transport: read response: %w", readErr)
	}

	// Clear the deadline before returning the connection to the pool so the
	// next caller starts with a clean socket.
	conn.SetDeadline(time.Time{}) //nolint:errcheck
	pool.Put(conn, nil)

	// Re-encode the message into a complete frame so DecodeResponse can parse
	// it — same pattern as connClientTransport.Send.
	var buf writerBuffer
	if err := codec.DefaultFrameCodec.WriteFrame(&buf, msg.Payload, codec.FrameMeta{
		ReqID:   msg.ReqID,
		MsgType: msg.MsgType,
		Flags:   msg.Flags,
	}); err != nil {
		return nil, err
	}
	return buf.data, nil
}

// poolFor returns the Pool for addr, creating it lazily if necessary.
func (t *PooledClientTransport) poolFor(addr string) (*Pool, error) {
	if v, ok := t.pools.Load(addr); ok {
		return v.(*Pool), nil
	}
	// Lazy creation. LoadOrStore ensures only one Pool is created per address
	// even under concurrent first-call races.
	p, err := NewPool(addr, t.opts)
	if err != nil {
		return nil, err
	}
	actual, loaded := t.pools.LoadOrStore(addr, p)
	if loaded {
		// Another goroutine won the race — close the pool we just built.
		p.Close()
	}
	return actual.(*Pool), nil
}
