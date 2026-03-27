# CoreRPC Quick Start

## 1. Define your service with Protobuf

```proto
// hello.proto
syntax = "proto3";
package hello;
option go_package = "github.com/yourorg/yourapp/proto";

message HelloRequest  { string name    = 1; }
message HelloResponse { string message = 1; }
```

Generate Go code:
```bash
protoc --go_out=. --go_opt=paths=source_relative hello.proto
```

---

## 2. Implement the handler

```go
func sayHello(ctx context.Context, req proto.Message) (proto.Message, error) {
    r := req.(*hello.HelloRequest)
    return &hello.HelloResponse{Message: "Hello, " + r.GetName()}, nil
}
```

---

## 3. Start the server

```go
import (
    "github.com/didi/corerpc/server"
    "github.com/didi/corerpc/transport/goroutine"
)

desc := server.ServiceDesc{
    ServiceName: "HelloService",
    Methods: []server.MethodDesc{
        {
            MethodName: "SayHello",
            NewRequest: func() proto.Message { return &hello.HelloRequest{} },
            Handler:    sayHello,
        },
    },
}

// Binary protocol on :8000, HTTP on :8080
svc := server.NewService(
    desc, ":8000",
    server.WithTransport(goroutine.New()),
    server.WithHTTP(":8080"),
)

srv := server.New()
srv.Register(svc)
srv.Serve(ctx)
```

### Switching transports

```go
import "github.com/didi/corerpc/transport/pool"
svc := server.NewService(desc, ":8000",
    server.WithTransport(pool.New()),
)

import "github.com/didi/corerpc/transport/reactor"
svc := server.NewService(desc, ":8000",
    server.WithTransport(reactor.New()),
)
```

---

## 4. Call with the binary client

```go
import (
    "github.com/didi/corerpc/client"
    "github.com/didi/corerpc/registry"
    "github.com/didi/corerpc/registry/memory"
)

reg := memory.New()
reg.Register(registry.ServiceInfo{
    Name:    "HelloService",
    Address: "127.0.0.1:8000",
})

c := client.New(
    client.WithServiceName("HelloService"),
    client.WithSelector(reg),
)

req := &hello.HelloRequest{Name: "World"}
rsp := &hello.HelloResponse{}
c.Call(ctx, "HelloService", "SayHello", req, rsp)
fmt.Println(rsp.GetMessage()) // Hello, World
```

---

## 5. Call with HTTP (curl)

```bash
# Encode request as protobuf bytes, pipe to curl
# For testing, use grpcurl or a small Go tool that marshals the request.
curl -s -X POST http://localhost:8080/HelloService/SayHello \
     -H 'Content-Type: application/protobuf' \
     --data-binary @req.bin
```

Or write a small Go snippet:
```go
bodyBytes, _ := proto.Marshal(&hello.HelloRequest{Name: "HTTP"})
resp, _ := http.Post(
    "http://localhost:8080/HelloService/SayHello",
    "application/protobuf",
    bytes.NewReader(bodyBytes),
)
respBody, _ := io.ReadAll(resp.Body)
rsp := &hello.HelloResponse{}
proto.Unmarshal(respBody, rsp)
fmt.Println(rsp.GetMessage()) // Hello, HTTP
```

---

## 6. Adding filters (middleware)

Server side — prepend custom filters to the default chain (Recovery + Logging):

```go
server.NewService(desc, ":8000",
    server.WithTransport(goroutine.New()),
    server.WithFilters(myAuthFilter, myTracingFilter),
)
```

Client side:

```go
client.New(
    client.WithServiceName("HelloService"),
    client.WithSelector(reg),
    client.WithFilters(myRetryFilter),
)
```

---

## 7. Service discovery

The `registry.Registry` and `registry.Selector` interfaces let you plug in any discovery backend (Consul, etcd, etc.).

The built-in `memory.Registry` is suitable for testing and single-node deployments:

```go
reg := memory.New()
reg.Register(registry.ServiceInfo{Name: "HelloService", Address: "10.0.0.1:8000"})
reg.Register(registry.ServiceInfo{Name: "HelloService", Address: "10.0.0.2:8000"})
// Select() picks a random instance.
```
