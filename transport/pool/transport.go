// Package pool provides a goroutine-pool-based ServerTransport.
//
// Architecture:
//   - Accept loop: one goroutine accepts connections, each gets a dedicated readLoop goroutine.
//   - readLoop: reads frames and submits handler tasks to the worker pool.
//   - Worker pool: fixed N goroutines consume tasks from a channel.
//   - writeLoop: each connection has a write channel and a dedicated writeLoop goroutine.
package pool

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/didi/corerpc/codec"
	"github.com/didi/corerpc/rpcerr"
	"github.com/didi/corerpc/transport"
)

const (
	defaultWorkers   = 64
	defaultQueueSize = 1024
	writeChanSize    = 64
)

// Transport is a goroutine-pool-based ServerTransport.
type Transport struct {
	frameCodec codec.FrameCodec
	workers    int
}

func New() *Transport {
	return &Transport{
		frameCodec: codec.DefaultFrameCodec,
		workers:    defaultWorkers,
	}
}

func WithWorkers(n int) func(*Transport) {
	return func(t *Transport) { t.workers = n }
}

func (t *Transport) ListenAndServe(ctx context.Context, opts transport.ServerTransportOptions) error {
	workerCount := opts.WorkerCount
	if workerCount <= 0 {
		workerCount = t.workers
	}

	pool := NewWorkerPool(workerCount, defaultQueueSize)
	defer pool.Stop()

	ln := opts.Listener
	if ln == nil {
		var err error
		ln, err = net.Listen("tcp", opts.Address)
		if err != nil {
			return fmt.Errorf("pool transport: listen %s: %w", opts.Address, err)
		}
	}

	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				return fmt.Errorf("pool transport: accept: %w", err)
			}
		}
		go t.readLoop(ctx, conn, opts.Handler, pool)
	}
}

type writeMsg struct {
	data []byte
	meta codec.FrameMeta
}

func (t *Transport) readLoop(ctx context.Context, conn net.Conn, handler transport.Handler, pool *WorkerPool) {
	writeCh := make(chan writeMsg, writeChanSize)
	go t.writeLoop(conn, writeCh)
	defer func() {
		close(writeCh)
	}()

	for {
		msg, err := t.frameCodec.ReadFrame(conn)
		if err != nil {
			return
		}

		// Capture for closure.
		captured := msg
		pool.Submit(func() {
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
			writeCh <- writeMsg{
				data: rspPayload,
				meta: codec.FrameMeta{
					ReqID:   captured.ReqID,
					MsgType: codec.MsgTypeResponse,
					Flags:   flags,
				},
			}
		})
	}
}

func (t *Transport) writeLoop(conn net.Conn, ch <-chan writeMsg) {
	defer conn.Close()
	for wm := range ch {
		if err := t.frameCodec.WriteFrame(conn, wm.data, wm.meta); err != nil {
			return
		}
	}
}
