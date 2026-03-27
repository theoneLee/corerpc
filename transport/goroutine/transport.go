// Package goroutine provides a one-goroutine-per-connection ServerTransport.
package goroutine

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/didi/corerpc/codec"
	"github.com/didi/corerpc/rpcerr"
	"github.com/didi/corerpc/transport"
)

// Transport is a ServerTransport that spawns one goroutine per connection.
type Transport struct {
	frameCodec codec.FrameCodec
}

func New() *Transport {
	return &Transport{frameCodec: codec.DefaultFrameCodec}
}

func (t *Transport) ListenAndServe(ctx context.Context, opts transport.ServerTransportOptions) error {
	ln := opts.Listener
	if ln == nil {
		var err error
		ln, err = net.Listen("tcp", opts.Address)
		if err != nil {
			return fmt.Errorf("goroutine transport: listen %s: %w", opts.Address, err)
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
				return fmt.Errorf("goroutine transport: accept: %w", err)
			}
		}
		go t.handleConn(ctx, conn, opts.Handler)
	}
}

func (t *Transport) handleConn(ctx context.Context, conn net.Conn, handler transport.Handler) {
	defer conn.Close()
	for {
		msg, err := t.frameCodec.ReadFrame(conn)
		if err != nil {
			return
		}

		rspPayload, err := handler(ctx, msg.Payload)
		var flags uint8
		if err != nil {
			flags = 0x01
			var re *rpcerr.Error
			if !errors.As(err, &re) {
				re = rpcerr.FromError(err)
			}
			rspPayload = rpcerr.Encode(re)
		}

		meta := codec.FrameMeta{
			ReqID:   msg.ReqID,
			MsgType: codec.MsgTypeResponse,
			Flags:   flags,
		}
		if err := t.frameCodec.WriteFrame(conn, rspPayload, meta); err != nil {
			return
		}
	}
}
