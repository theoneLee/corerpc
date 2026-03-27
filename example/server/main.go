// Example server: registers the HelloService on both CoreRPC binary protocol
// (TCP :8000) and HTTP (:8080), using the goroutine transport.
// Demonstrates the Recovery filter catching a panic in PanicHello.
// Send SIGUSR2 to trigger a hot restart (fd inheritance, zero downtime).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	hello "github.com/didi/corerpc/example/proto"
	"github.com/didi/corerpc/filter/builtin"
	"github.com/didi/corerpc/server"
	"github.com/didi/corerpc/transport/goroutine"

	"google.golang.org/protobuf/proto"
)

// helloHandler implements the SayHello method.
func helloHandler(ctx context.Context, req proto.Message) (proto.Message, error) {
	r, ok := req.(*hello.HelloRequest)
	if !ok {
		return nil, fmt.Errorf("unexpected request type %T", req)
	}
	return &hello.HelloResponse{
		Message: fmt.Sprintf("Hello, %s! (from CoreRPC)", r.GetName()),
	}, nil
}

// panicHandler always panics — the Recovery filter will catch it.
func panicHandler(ctx context.Context, req proto.Message) (proto.Message, error) {
	panic("intentional panic in PanicHello")
}

func main() {
	log.Printf("CoreRPC server starting, PID=%d (send SIGUSR2 to hot-restart)", os.Getpid())

	desc := server.ServiceDesc{
		ServiceName: "HelloService",
		Methods: []server.MethodDesc{
			{
				MethodName: "SayHello",
				NewRequest: func() proto.Message { return &hello.HelloRequest{} },
				Handler:    helloHandler,
			},
			{
				MethodName: "PanicHello",
				NewRequest: func() proto.Message { return &hello.HelloRequest{} },
				Handler:    panicHandler,
			},
		},
	}

	svc := server.NewService(
		desc,
		":8000",
		server.WithTransport(goroutine.New()),
		server.WithHTTP(":8080"),
		// Explicitly add Recovery + Logging filters (already default, shown here for clarity).
		server.WithFilters(builtin.Recovery(), builtin.Logging()),
	)

	srv := server.New()
	srv.Register(svc)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	log.Println("CoreRPC server listening on :8000 (binary) and :8080 (HTTP)")
	if err := srv.ServeWithRestart(ctx); err != nil {
		log.Fatal(err)
	}
}
