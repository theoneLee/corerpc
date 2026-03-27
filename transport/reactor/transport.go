// Package reactor provides a Reactor-pattern ServerTransport.
//
// Architecture:
//   - Main Reactor: monitors the server listener fd for accept events.
//   - Sub Reactors (GOMAXPROCS): each owns an epoll/kqueue instance.
//   - New connections are distributed round-robin to Sub Reactors.
//   - Sub Reactor loop: blocks on epoll_wait/kevent, reads frames on ready fds,
//     and submits handler tasks to a shared worker pool.
//   - Worker pool: processes business logic and writes responses.
//
// Platform-specific poller implementations are in reactor_linux.go (epoll)
// and reactor_darwin.go (kqueue).
package reactor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/didi/corerpc/codec"
	"github.com/didi/corerpc/rpcerr"
	"github.com/didi/corerpc/transport"
)

const (
	defaultWorkers   = 64
	defaultQueueSize = 4096
)

// poller is the platform-specific interface implemented by epoll/kqueue.
type poller interface {
	// add registers fd for read-readiness notification.
	add(fd int) error
	// wait blocks until at least one fd is ready, calls cb for each.
	wait(cb func(fd int)) error
	// close releases the poller resources.
	close() error
}

// connState holds per-connection state.
type connState struct {
	conn    net.Conn
	writeCh chan writeMsg
	mu      sync.Mutex // protects conn reads (single reader per conn, but kept for safety)
}

type writeMsg struct {
	data []byte
	meta codec.FrameMeta
}

// Transport is the Reactor-based ServerTransport.
type Transport struct {
	frameCodec  codec.FrameCodec
	numReactors int
	workers     int
}

func New() *Transport {
	return &Transport{
		frameCodec:  codec.DefaultFrameCodec,
		numReactors: runtime.GOMAXPROCS(0),
		workers:     defaultWorkers,
	}
}

func (t *Transport) ListenAndServe(ctx context.Context, opts transport.ServerTransportOptions) error {
	workerCount := opts.WorkerCount
	if workerCount <= 0 {
		workerCount = t.workers
	}

	ln := opts.Listener
	if ln == nil {
		var err error
		ln, err = net.Listen("tcp", opts.Address)
		if err != nil {
			return fmt.Errorf("reactor transport: listen %s: %w", opts.Address, err)
		}
	}
	defer ln.Close()

	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	// Shared worker pool.
	wpool := newWorkerPool(workerCount, defaultQueueSize)
	defer wpool.stop()

	// connMap maps fd -> connState.
	var connMapMu sync.RWMutex
	connMap := make(map[int]*connState)

	// Create sub-reactors.
	subPollers := make([]poller, t.numReactors)
	for i := range subPollers {
		p, err := newPoller()
		if err != nil {
			return fmt.Errorf("reactor transport: create sub-reactor: %w", err)
		}
		subPollers[i] = p
		go t.subReactorLoop(ctx, p, &connMapMu, connMap, opts.Handler, wpool)
	}
	defer func() {
		for _, p := range subPollers {
			p.close()
		}
	}()

	var roundRobin atomic.Uint64

	// Main reactor: accept loop.
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				return fmt.Errorf("reactor transport: accept: %w", err)
			}
		}

		fd, err := connFd(conn)
		if err != nil {
			conn.Close()
			continue
		}

		cs := &connState{
			conn:    conn,
			writeCh: make(chan writeMsg, 64),
		}
		go t.writeLoop(cs)

		connMapMu.Lock()
		connMap[fd] = cs
		connMapMu.Unlock()

		// Distribute to sub-reactor round-robin.
		idx := int(roundRobin.Add(1)-1) % t.numReactors
		if err := subPollers[idx].add(fd); err != nil {
			conn.Close()
			connMapMu.Lock()
			delete(connMap, fd)
			connMapMu.Unlock()
		}
	}
}

func (t *Transport) subReactorLoop(
	ctx context.Context,
	p poller,
	mu *sync.RWMutex,
	connMap map[int]*connState,
	handler transport.Handler,
	wpool *workerPool,
) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		err := p.wait(func(fd int) {
			mu.RLock()
			cs, ok := connMap[fd]
			mu.RUnlock()
			if !ok {
				return
			}

			cs.mu.Lock()
			msg, err := t.frameCodec.ReadFrame(cs.conn)
			cs.mu.Unlock()

			if err != nil {
				// Connection closed or error: clean up.
				mu.Lock()
				delete(connMap, fd)
				mu.Unlock()
				close(cs.writeCh)
				return
			}

			captured := msg
			wpool.submit(func() {
				rspPayload, herr := handler(ctx, captured.Payload)
				var flags uint8
				if herr != nil {
					flags = 0x01
					var re *rpcerr.Error
					if !errors.As(herr, &re) {
						re = rpcerr.FromError(herr)
					}
					rspPayload = rpcerr.Encode(re)
				}
				cs.writeCh <- writeMsg{
					data: rspPayload,
					meta: codec.FrameMeta{
						ReqID:   captured.ReqID,
						MsgType: codec.MsgTypeResponse,
						Flags:   flags,
					},
				}
			})
		})
		if err != nil {
			return
		}
	}
}

func (t *Transport) writeLoop(cs *connState) {
	defer cs.conn.Close()
	for wm := range cs.writeCh {
		if err := t.frameCodec.WriteFrame(cs.conn, wm.data, wm.meta); err != nil {
			return
		}
	}
}

// workerPool is a minimal goroutine pool for the reactor.
type workerPool struct {
	ch chan func()
	wg sync.WaitGroup
}

func newWorkerPool(n, q int) *workerPool {
	p := &workerPool{ch: make(chan func(), q)}
	for i := 0; i < n; i++ {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			for f := range p.ch {
				f()
			}
		}()
	}
	return p
}

func (p *workerPool) submit(f func()) { p.ch <- f }
func (p *workerPool) stop() {
	close(p.ch)
	p.wg.Wait()
}
