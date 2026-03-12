// Example client: demonstrates both binary-protocol and HTTP calls to HelloService.
// Also shows Recovery filter in action by calling PanicHello.
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/didi/corerpc/client"
	"github.com/didi/corerpc/codec"
	hello "github.com/didi/corerpc/example/proto"
	"github.com/didi/corerpc/registry"
	"github.com/didi/corerpc/registry/memory"

	"google.golang.org/protobuf/proto"
)

func main() {
	// ── Binary protocol client ──────────────────────────────────────────────
	reg := memory.New()
	_ = reg.Register(registry.ServiceInfo{
		Name:    "HelloService",
		Address: "127.0.0.1:8000",
	})

	c := client.New(
		client.WithServiceName("HelloService"),
		client.WithSelector(reg),
	)

	// Normal call via binary protocol.
	req := &hello.HelloRequest{Name: "World"}
	rsp := &hello.HelloResponse{}
	if err := c.Call(context.Background(), "HelloService", "SayHello", req, rsp); err != nil {
		log.Fatalf("Binary SayHello failed: %v", err)
	}
	fmt.Printf("[Binary] SayHello response: %s\n", rsp.GetMessage())

	// Call PanicHello — server-side Recovery filter catches the panic and
	// returns an error response instead of crashing the server.
	panicRsp := &hello.HelloResponse{}
	err := c.Call(context.Background(), "HelloService", "PanicHello", req, panicRsp)
	if err != nil {
		fmt.Printf("[Binary] PanicHello returned error (expected): %v\n", err)
	} else {
		log.Println("[Binary] PanicHello should have returned an error")
	}

	// ── HTTP client ─────────────────────────────────────────────────────────
	httpSayHello("World")
	httpPanicHello("World")
}

// httpSayHello calls SayHello via HTTP POST.
func httpSayHello(name string) {
	body, err := proto.Marshal(&hello.HelloRequest{Name: name})
	if err != nil {
		log.Fatalf("HTTP marshal: %v", err)
	}

	resp, err := http.Post(
		"http://127.0.0.1:8080/HelloService/SayHello",
		"application/protobuf",
		bytes.NewReader(body),
	)
	if err != nil {
		log.Fatalf("HTTP SayHello: %v", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		fmt.Printf("[HTTP] SayHello error (status %d): %s\n", resp.StatusCode, respBody)
		return
	}

	rsp := &hello.HelloResponse{}
	if err := codec.DefaultSerializer.Unmarshal(respBody, rsp); err != nil {
		log.Fatalf("HTTP unmarshal: %v", err)
	}
	fmt.Printf("[HTTP] SayHello response: %s\n", rsp.GetMessage())
}

// httpPanicHello calls PanicHello via HTTP — server Recovery filter catches
// the panic and returns HTTP 500.
func httpPanicHello(name string) {
	body, err := proto.Marshal(&hello.HelloRequest{Name: name})
	if err != nil {
		log.Fatalf("HTTP marshal: %v", err)
	}

	resp, err := http.Post(
		"http://127.0.0.1:8080/HelloService/PanicHello",
		"application/protobuf",
		bytes.NewReader(body),
	)
	if err != nil {
		log.Fatalf("HTTP PanicHello: %v", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	fmt.Printf("[HTTP] PanicHello returned (status %d): %s\n", resp.StatusCode, bytes.TrimSpace(respBody))
}
