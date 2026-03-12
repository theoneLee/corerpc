package goroutine_test

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"github.com/didi/corerpc/codec"
	"github.com/didi/corerpc/transport"
	"github.com/didi/corerpc/transport/goroutine"
)

// echo handler returns whatever payload it receives.
func echoHandler(ctx context.Context, req []byte) ([]byte, error) {
	return req, nil
}

func TestGoroutineTransportEcho(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Pick a free port.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	t.Log("server address:", addr)

	// Start server in background.
	errCh := make(chan error, 1)
	go func() {
		errCh <- goroutine.New().ListenAndServe(ctx, transport.ServerTransportOptions{
			Address: addr,
			Handler: echoHandler,
		})
	}()

	// Give server time to bind.
	time.Sleep(50 * time.Millisecond)

	// Send a frame manually.
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	payload := []byte("hello transport")
	meta := codec.FrameMeta{ReqID: 1, MsgType: codec.MsgTypeRequest}
	if err := codec.DefaultFrameCodec.WriteFrame(conn, payload, meta); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}

	msg, err := codec.DefaultFrameCodec.ReadFrame(conn)
	if err != nil {
		t.Fatalf("ReadFrame: %v", err)
	}
	if !bytes.Equal(msg.Payload, payload) {
		t.Errorf("payload: got %q, want %q", msg.Payload, payload)
	}
	if msg.MsgType != codec.MsgTypeResponse {
		t.Errorf("MsgType: got %d, want %d", msg.MsgType, codec.MsgTypeResponse)
	}
	if msg.ReqID != 1 {
		t.Errorf("ReqID: got %d, want 1", msg.ReqID)
	}
}

func TestGoroutineTransportMultipleRequests(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()

	go goroutine.New().ListenAndServe(ctx, transport.ServerTransportOptions{
		Address: addr,
		Handler: echoHandler,
	})
	time.Sleep(50 * time.Millisecond)

	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	for i := uint32(1); i <= 5; i++ {
		payload := []byte{byte(i)}
		meta := codec.FrameMeta{ReqID: i, MsgType: codec.MsgTypeRequest}
		if err := codec.DefaultFrameCodec.WriteFrame(conn, payload, meta); err != nil {
			t.Fatalf("req %d WriteFrame: %v", i, err)
		}
		msg, err := codec.DefaultFrameCodec.ReadFrame(conn)
		if err != nil {
			t.Fatalf("req %d ReadFrame: %v", i, err)
		}
		if msg.ReqID != i {
			t.Errorf("req %d: ReqID got %d, want %d", i, msg.ReqID, i)
		}
	}
}
