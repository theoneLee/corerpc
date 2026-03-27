# CoreRPC Framework Design

## Overview

CoreRPC is a minimal, educational Go RPC framework. It demonstrates the core building blocks of a production RPC system:

- Custom binary TCP protocol with a length-delimited frame
- Protobuf serialization
- Three server transport implementations (goroutine, pool, reactor)
- Multi-protocol support (binary + HTTP on the same service)
- Service discovery interface with an in-memory implementation
- Filter/middleware chain (server and client side)

---

## Directory Structure

```
corerpc_cc/
├── codec/               # Frame protocol + Protobuf serialization
├── transport/           # Three server transport implementations
│   ├── goroutine/       # One goroutine per connection
│   ├── pool/            # Goroutine pool
│   └── reactor/         # epoll (Linux) / kqueue (macOS)
├── registry/            # Service discovery interfaces + memory impl
├── filter/              # Middleware chain
│   └── builtin/         # logging, recovery
├── protocol/            # Protocol interface
│   ├── corerpc/         # Binary protocol implementation
│   └── http/            # HTTP adapter
├── server/              # Server + Service
├── client/              # Client
├── config/              # Configuration
├── rpcerr/              # Typed error codes + wire encode/decode
└── example/             # Hello world demo
```

---

## Component Responsibilities

### codec/

**frame.go** defines the binary wire format:

```
+--------+--------+--------+--------+---------+----------+----------+
| Magic  |Version |MsgType | Flags  |  ReqID  | BodyLen  |  Body    |
| 2bytes | 1byte  | 1byte  | 1byte  | 4 bytes | 4 bytes  | N bytes  |
+--------+--------+--------+--------+---------+----------+----------+
                    Total header = 13 bytes
```

- `Magic` (0xC0EC): identifies a CoreRPC frame.
- `MsgType`: `0x01` = request, `0x02` = response.
- `Flags`: bit 0 = error flag (body carries encoded error on error; see [error-codes.md](error-codes.md)).
- `ReqID`: correlates request/response pairs.
- `BodyLen + Body`: length-prefixed payload.

**proto.go** — `ProtoSerializer` wraps `proto.Marshal` / `proto.Unmarshal`.

**codec.go** — `Serializer` and `FrameCodec` interfaces, `Message` struct.

---

### transport/

`ServerTransport` interface:
```go
ListenAndServe(ctx context.Context, opts ServerTransportOptions) error
```
`Handler` = `func(ctx, payload []byte) ([]byte, error)` — called per decoded frame.

`ClientTransport` interface:
```go
Send(ctx context.Context, req []byte, opts ClientTransportOptions) ([]byte, error)
```

#### goroutine transport (`transport/goroutine/`)

```
Accept → go handleConn(conn)
handleConn: for { ReadFrame → Handler → WriteFrame }
```

Simplest model. One goroutine per connection. Low overhead for small connection counts.

#### pool transport (`transport/pool/`)

```
Accept → go readLoop(conn)
readLoop: ReadFrame → pool.Submit(task)
worker: task() → handler → writeCh <- response
writeLoop: writeCh → WriteFrame
```

Fixed worker pool bounds goroutine count. Per-connection write channel maintains response ordering.

#### reactor transport (`transport/reactor/`)

```
Main Reactor (Accept loop)
  └─ new conn fd → round-robin → Sub Reactor[i].add(fd)

Sub Reactor[i] (one per GOMAXPROCS)
  epoll_wait / kevent → fd ready → ReadFrame → pool.submit(task)

Worker pool
  task → handler → connState.writeCh <- response

writeLoop (per conn)
  writeCh → WriteFrame
```

All connection fds are set non-blocking (`syscall.SetNonblock`). Sub reactors use:
- Linux: `epoll_create1`, `EpollCtl`, `EpollWait` (build tag: `linux`)
- macOS: `kqueue`, `Kevent` with `EVFILT_READ` (build tag: `darwin`)

This avoids Go runtime goroutine overhead for idle connections.

---

### registry/

Two interfaces:

```go
type Registry interface {
    Register(info ServiceInfo) error
    Deregister(name string) error
}

type Selector interface {
    Select(serviceName string) (*ServiceInfo, error)
}
```

`registry/memory.Registry` implements both. `Select` picks a random instance (random load balancing).

---

### filter/

```go
type Filter interface {
    Handle(ctx context.Context, req interface{}, next Handler) (interface{}, error)
}
```

`filter.Chain(filters, final)` builds a `Handler` that wraps filters outermost-first. Filters execute in declaration order; each calls `next` to proceed.

Built-in filters (`filter/builtin/`):
- `Logging()`: logs request type and elapsed time.
- `Recovery()`: catches panics and converts them to errors.

---

### protocol/

```go
type Protocol interface {
    DecodeRequest(ctx context.Context, r io.Reader) (*Request, error)
    EncodeResponse(ctx context.Context, w io.Writer, rsp *Response) error
}
```

**protocol/corerpc/** — Binary protocol. The frame body carries an envelope:
```
[ServiceLen(2)][ServiceName][MethodLen(2)][MethodName][ProtoBody...]
```
This allows multiplexing multiple services over a single transport address.

**protocol/http/** — HTTP adapter. Maps `POST /{ServiceName}/{MethodName}` to the same internal `Request` struct. Request/response bodies are raw protobuf bytes (`Content-Type: application/protobuf`). Error responses use JSON (`Content-Type: application/json`); see [error-codes.md](error-codes.md).

---

### rpcerr/

Typed error code system. All framework and business errors carry a `Code` and a `Message`.

```go
type Error struct {
    Code    Code
    Message string
}
```

Code ranges:

| Range | Owner |
|---|---|
| 0 | Success |
| 1–99 | Codec / framing |
| 100–199 | Routing (method/service not found) |
| 200–299 | Framework internal (unmarshal, marshal, panic) |
| 10000+ | Business / application |

See [error-codes.md](error-codes.md) for full usage guide.

---

### server/

`Server` manages a list of `Service` instances, starting each in a goroutine and waiting for context cancellation or error.

`Service` holds:
- A `ServiceDesc` (service name + method map)
- A `ServerTransport` (goroutine/pool/reactor)
- A filter chain
- Optional HTTP address

Request flow (binary protocol):
```
transport.ReadFrame
  → service.handleRaw (decode envelope)
    → service.dispatch
      → filter.Chain
        → codec.Unmarshal(pbReq)
          → MethodHandler(ctx, pbReq) → pbRsp
        → codec.Marshal(pbRsp)
      → transport.WriteFrame
```

HTTP flow:
```
http.ServeHTTP
  → parse URL path → protocol.Request
    → service.dispatchHTTP → service.dispatch
      → (same filter chain as above)
```

---

### client/

`Client.Call(ctx, serviceName, methodName, pbReq, pbRsp)`:

```
client.Call
  → codec.Marshal(pbReq)
    → corerpc.EncodeRequest (frame with envelope)
      → registry.Selector.Select (resolve address)
        → filter.Chain
          → transport.Send (dial, write, read response frame)
        → corerpc.DecodeResponse
          → codec.Unmarshal(pbRsp)
```

The default `ClientTransport` dials a new TCP connection per call (simple, no pooling). For production use, replace it with a connection-pooling transport via `client.WithTransport`.

---

## Two-Layer Protocol Design

The wire protocol is split into two independent layers, each with a single responsibility.

### Layer 1 — Transport Frame (`codec/frame.go`)

```
+--------+--------+--------+--------+---------+----------+
| Magic  |Version |MsgType | Flags  |  ReqID  | BodyLen  |  Body (N bytes)
| 2bytes | 1byte  | 1byte  | 1byte  | 4 bytes | 4 bytes  |
+--------+--------+--------+--------+---------+----------+
```

Responsibilities:
- **Framing**: length-prefix (`BodyLen`) solves TCP stream segmentation (粘包)
- **Identity**: `Magic` (0xC0EC) rejects non-CoreRPC bytes early
- **Correlation**: `ReqID` pairs every request with its response
- **Error signalling**: `Flags` bit 0 marks an error frame (body = encoded `rpcerr`)

This layer knows nothing about services or methods — it only sees opaque `Body` bytes.

### Layer 2 — Application Envelope (`protocol/corerpc/`)

The `Body` from Layer 1 is further structured as:

```
[SvcLen(2)][ServiceName...][MethLen(2)][MethodName...][protobuf bytes...]
```

Responsibilities:
- **Routing**: extract `ServiceName` and `MethodName` for dispatch
- **Payload isolation**: everything after the method name is raw protobuf, handed to the codec

`DecodeRequest` chains both layers:

```go
msg, _  := p.codec.ReadFrame(r)               // Layer 1: frame → Body bytes
svc, meth, body, _ := decodeEnvelope(msg.Payload) // Layer 2: Body → routing + payload
return &protocol.Request{ReqID: msg.ReqID, ServiceName: svc, MethodName: meth, Payload: body}
```

### HTTP Adapter (`protocol/http/`)

HTTP bypasses `codec/frame.go` entirely. The transport layer is HTTP/1.1 itself; routing comes from the URL path `/{ServiceName}/{MethodName}`. The adapter constructs `protocol.Request` directly from the HTTP request and passes the body (raw protobuf) as `Payload`.

### Comparison

| Concern | Binary (codec + corerpc) | HTTP |
|---|---|---|
| Framing / segmentation | `codec.ReadFrame` (13-byte header) | HTTP chunked / Content-Length |
| Routing | Envelope inside frame body | URL path `/{svc}/{method}` |
| Error encoding | `Flags=1` + `rpcerr` binary | JSON `{"code":N,"message":"..."}` |
| ReqID | Frame header field | Not used (HTTP is req/rsp matched by connection) |

`protocol.Request` is the unified abstraction produced by both paths. Everything downstream (filter chain, dispatch, handler) is protocol-agnostic.

---

## Hot Restart

Hot restart lets a new process binary take over serving without dropping in-flight connections or causing clients to see TCP resets.

### Signal and entry point

`SIGUSR2` → `server.ServeWithRestart(ctx)` (`server/server.go`)

### Mechanism

```
Parent process                          Child process
───────────────────────────────────────────────────────────
1. receive SIGUSR2
2. collect bound net.Listeners
   (s.listener, s.httpListener per Service)
3. forkChild(listeners)
   - extract os.File from each Listener
   - pass fds via ExtraFiles (fd 3, 4, …)
   - set env CORERPC_FD_<name>=<fdN>              → 4. os.Exec (same binary)
   - exec child                                   → 5. inheritedListener(key)
                                                       os.NewFile(fdN) → net.FileListener
                                                  → 6. serveWithListeners(ctx, ln, httpLn)
                                                       bind() skips net.Listen (ln != nil)
                                                       transport.ListenAndServe with same fd
                                                       child is now Accept()-ing
7. cancelServ() — stop accepting new conns
8. drain in-flight requests (drainWg.Wait)
   with 30 s timeout (drainTimeout)
9. os.Exit(0)
```

### Why zero client disruption

The kernel `listen` backlog is attached to the socket fd, not the process. While the parent drains, new client connections queue in the kernel backlog. The child, already calling `Accept()` on the same fd, dequeues them immediately. Clients never see a connection refused or reset.

### Drain timeout

The parent waits at most `drainTimeout` (30 s) for in-flight handlers to finish. If a handler is stuck (long-lived stream, deadlock), the parent exits anyway after the timeout, logging a warning. This prevents the parent from blocking indefinitely and allows hot restart to proceed regardless.

### Constraints

- **Reactor transport not supported**: epoll/kqueue fds are process-local kernel structures and cannot be meaningfully inherited across `exec`. Use `goroutine` or `pool` transport when hot restart is needed.
- **No generation guard**: nothing prevents a child from also responding to `SIGUSR2` and spawning a grandchild. Production deployments should use a process supervisor (e.g. systemd, supervisord) to coordinate restarts.

---

## Data Flow Summary

```
[Client]                              [Server]
  pbReq
  │ codec.Marshal          → proto bytes
  │ corerpc.EncodeRequest  → envelope = [SvcLen(2)][Svc][MethLen(2)][Meth][proto]
  │ codec.WriteFrame       → frame (sent over TCP):
  │
  │  ┌────────┬───────┬─────────┬───────┬────────┬─────────┬──────────────────────────────────────┐
  │  │Magic(2)│Ver(1) │Type=1(1)│Flags(1)│ReqID(4)│BodyLen(4)│SvcLen(2)+Svc+MethLen(2)+Meth+proto │
  │  └────────┴───────┴─────────┴───────┴────────┴─────────┴──────────────────────────────────────┘
  │  ◄───────────────── 13-byte header ────────────────────►◄──────────── Body (envelope) ─────────►
  │
  ├─── TCP ──────────────────────────────────────────────────────────────────►
  │                                              transport.ReadFrame
  │                                              decodeEnvelope
  │                                              filter.Chain
  │                                              codec.Unmarshal → MethodHandler
  │                                              codec.Marshal(rsp) → proto bytes
  │                                              transport.WriteFrame → frame (sent over TCP):
  │
  │  Normal response (Flags=0x00):
  │  ┌────────┬───────┬─────────┬────────┬────────┬──────────┬────────────────┐
  │  │Magic(2)│Ver(1) │Type=2(1)│Flags=0 │ReqID(4)│BodyLen(4)│  proto bytes   │
  │  └────────┴───────┴─────────┴────────┴────────┴──────────┴────────────────┘
  │
  │  Error response (Flags=0x01):
  │  ┌────────┬───────┬─────────┬────────┬────────┬──────────┬──────────────────────────┐
  │  │Magic(2)│Ver(1) │Type=2(1)│Flags=1 │ReqID(4)│BodyLen(4)│ErrCode(4,BE)+message(UTF8)│
  │  └────────┴───────┴─────────┴────────┴────────┴──────────┴──────────────────────────┘
  │
  │◄── TCP ──────────────────────────────────────────────────────────────────
  │
  corerpc.DecodeResponse  (checks Flags; if 0x01 → rpcerr.Decode → *rpcerr.Error)
  codec.Unmarshal → pbRsp
```

```
HTTP Protocol Data Flow

  [Client]                                    [Server]
    pbReq
    │ codec.Marshal              → proto bytes (raw protobuf-encoded request)
    │
    │  HTTP Request:
    │  POST /{ServiceName}/{MethodName} HTTP/1.1
    │  Content-Type: application/protobuf
    │
    │  ┌─────────────────────────────────────────────────────────────┐
    │  │ POST /HelloService/SayHello HTTP/1.1                        │
    │  │ Host: localhost:8080                                        │
    │  │ Content-Type: application/protobuf                         │
    │  │ Content-Length: N                                          │
    │  │                                                             │
    │  │ <proto bytes>  (raw serialized pbReq, no envelope)         │
    │  └─────────────────────────────────────────────────────────────┘
    │
    ├─── TCP/HTTP ──────────────────────────────────────────────────►
    │                                          net/http.ServeMux
    │                                          protohttp.Handler.ServeHTTP
    │                                            strings.SplitN(path) → ServiceName, MethodName
    │                                            io.ReadAll(r.Body)   → proto bytes
    │                                            build protocol.Request{ServiceName, MethodName,
  Payload}
    │                                            h.Dispatcher(ctx, req)  [= Service.dispatchHTTP]
    │                                              dispatch(body)
    │                                                filter.Chain
    │                                                codec.Unmarshal → MethodHandler
    │                                                codec.Marshal(rsp) → proto bytes
    │
    │  Normal response (HTTP 200):
    │  ┌─────────────────────────────────────────────────────────────┐
    │  │ HTTP/1.1 200 OK                                             │
    │  │ Content-Type: application/protobuf                         │
    │  │                                                             │
    │  │ <proto bytes>  (raw serialized pbRsp)                      │
    │  └─────────────────────────────────────────────────────────────┘
    │
    │  Error response:
    │  ┌─────────────────────────────────────────────────────────────┐
    │  │ HTTP/1.1 {mapped status}                                    │
    │  │ Content-Type: application/json                             │
    │  │                                                             │
    │  │ {"code": N, "message": "..."}                              │
    │  └─────────────────────────────────────────────────────────────┘
    │  HTTP status mapping:
    │    code 0           → 200 OK
    │    code 1–99        → 400 Bad Request    (codec errors)
    │    code 100–199     → 404 Not Found      (routing errors)
    │    code 200–299     → 500 Internal Error (internal errors)
    │    code ≥10000      → 200 OK             (business errors)
    │
    │◄── TCP/HTTP ──────────────────────────────────────────────────
    │
    http.Response body
    codec.Unmarshal → pbRsp

  Key differences vs binary protocol:

  ┌──────────────────┬─────────────────────────────────────┬─────────────────────────────────┐
  │    Dimension     │          Binary (CoreRPC)           │              HTTP               │
  ├──────────────────┼─────────────────────────────────────┼─────────────────────────────────┤
  │ Framing          │ 13-byte header + envelope           │ HTTP headers + URL path         │
  ├──────────────────┼─────────────────────────────────────┼─────────────────────────────────┤
  │ Service/Method   │ Envelope:                           │ URL path: /{Svc}/{Meth}         │
  │ routing          │ [SvcLen][Svc][MethLen][Meth]        │                                 │
  ├──────────────────┼─────────────────────────────────────┼─────────────────────────────────┤
  │ Request ID       │ ReqID(4) in frame header            │ None (HTTP request/response     │
  │                  │                                     │ pairing)                        │
  ├──────────────────┼─────────────────────────────────────┼─────────────────────────────────┤
  │ Error encoding   │ Flags=0x01 + [ErrCode(4)][message]  │ JSON {"code":N,"message":"..."} │
  │                  │ in body                             │  + HTTP status                  │
  ├──────────────────┼─────────────────────────────────────┼─────────────────────────────────┤
  │ Success body     │ Raw proto bytes                     │ Raw proto bytes (same)          │
  ├──────────────────┼─────────────────────────────────────┼─────────────────────────────────┤
  │ No envelope      │ No — binary body only after         │ No — body is raw proto directly │
  │ wrapper          │ stripping frame+envelope            │                                 │
  └──────────────────┴─────────────────────────────────────┴─────────────────────────────────┘
```