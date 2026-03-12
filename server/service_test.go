package server_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/didi/corerpc/codec"
	hello "github.com/didi/corerpc/example/proto"
	"github.com/didi/corerpc/protocol/corerpc"
	"github.com/didi/corerpc/server"
	"github.com/didi/corerpc/transport/goroutine"

	"google.golang.org/protobuf/proto"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("freeAddr: %v", err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

func startService(t *testing.T, addr string) context.CancelFunc {
	t.Helper()
	desc := server.ServiceDesc{
		ServiceName: "HelloService",
		Methods: []server.MethodDesc{
			{
				MethodName: "SayHello",
				NewRequest: func() proto.Message { return &hello.HelloRequest{} },
				Handler: func(ctx context.Context, req proto.Message) (proto.Message, error) {
					r := req.(*hello.HelloRequest)
					return &hello.HelloResponse{Message: "Hi " + r.GetName()}, nil
				},
			},
		},
	}
	svc := server.NewService(desc, addr, server.WithTransport(goroutine.New()))
	srv := server.New()
	srv.Register(svc)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	go srv.Serve(ctx)
	time.Sleep(50 * time.Millisecond)
	return cancel
}

func callSayHello(t *testing.T, addr, name string) string {
	t.Helper()
	p := corerpc.New()

	body, err := codec.DefaultSerializer.Marshal(&hello.HelloRequest{Name: name})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	frame, err := p.EncodeRequest(1, "HelloService", "SayHello", body)
	if err != nil {
		t.Fatalf("EncodeRequest: %v", err)
	}

	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write(frame); err != nil {
		t.Fatalf("write: %v", err)
	}

	msg, err := codec.DefaultFrameCodec.ReadFrame(conn)
	if err != nil {
		t.Fatalf("ReadFrame: %v", err)
	}
	if msg.Flags&0x01 != 0 {
		t.Fatalf("server error: %s", msg.Payload)
	}

	rsp := &hello.HelloResponse{}
	if err := codec.DefaultSerializer.Unmarshal(msg.Payload, rsp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return rsp.GetMessage()
}

func TestServiceSayHello(t *testing.T) {
	addr := freeAddr(t)
	cancel := startService(t, addr)
	defer cancel()

	got := callSayHello(t, addr, "World")
	want := "Hi World"
	if got != want {
		t.Errorf("SayHello: got %q, want %q", got, want)
	}
}

func TestServiceMethodNotFound(t *testing.T) {
	addr := freeAddr(t)
	cancel := startService(t, addr)
	defer cancel()

	p := corerpc.New()
	body, _ := codec.DefaultSerializer.Marshal(&hello.HelloRequest{Name: "x"})
	frame, _ := p.EncodeRequest(2, "HelloService", "NonExistent", body)

	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	conn.Write(frame)

	msg, err := codec.DefaultFrameCodec.ReadFrame(conn)
	if err != nil {
		t.Fatalf("ReadFrame: %v", err)
	}
	if msg.Flags&0x01 == 0 {
		t.Error("expected error flag set for unknown method")
	}
}

func TestServerNoServices(t *testing.T) {
	srv := server.New()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := srv.Serve(ctx)
	if err == nil {
		t.Error("expected error for server with no services")
	}
}

func TestServiceHTTP(t *testing.T) {
	tcpAddr := freeAddr(t)
	httpAddr := freeAddr(t)

	desc := server.ServiceDesc{
		ServiceName: "HelloService",
		Methods: []server.MethodDesc{
			{
				MethodName: "SayHello",
				NewRequest: func() proto.Message { return &hello.HelloRequest{} },
				Handler: func(ctx context.Context, req proto.Message) (proto.Message, error) {
					r := req.(*hello.HelloRequest)
					return &hello.HelloResponse{Message: fmt.Sprintf("HTTP Hi %s", r.GetName())}, nil
				},
			},
		},
	}
	svc := server.NewService(desc, tcpAddr,
		server.WithTransport(goroutine.New()),
		server.WithHTTP(httpAddr),
	)
	srv := server.New()
	srv.Register(svc)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go srv.Serve(ctx)
	time.Sleep(80 * time.Millisecond)

	reqBody, err := codec.DefaultSerializer.Marshal(&hello.HelloRequest{Name: "HTTP"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	resp, err := http.Post(
		fmt.Sprintf("http://%s/HelloService/SayHello", httpAddr),
		"application/protobuf",
		bytes.NewReader(reqBody),
	)
	if err != nil {
		t.Fatalf("HTTP call: %v", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	rsp := &hello.HelloResponse{}
	if err := codec.DefaultSerializer.Unmarshal(respBody, rsp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if rsp.GetMessage() != "HTTP Hi HTTP" {
		t.Errorf("got %q, want %q", rsp.GetMessage(), "HTTP Hi HTTP")
	}
}
