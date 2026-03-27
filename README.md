## overview

CoreRPC is a minimal, educational Go RPC framework. It demonstrates the core building blocks of a production RPC system:

- Custom binary TCP protocol with a length-delimited frame
- Protobuf serialization
- Three server transport implementations (goroutine, pool, reactor)
- Multi-protocol support (binary + HTTP on the same service)
- Service discovery interface with an in-memory implementation
- Filter/middleware chain (server and client side)



## design docs
ref `docs/design.md`


## quickstart
ref `docs/quickstart.md`