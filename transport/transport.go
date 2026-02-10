package transport

import "context"

// Request 代表一个抽象的传输层请求.
// 它已经脱离了业务具体的结构体，仅仅是“发送给谁”、“发什么”的二进制载体.
type Request struct {
	ServiceName string            // 目标服务名 (用于路由)
	MethodName  string            // 目标方法名 (用于路由)
	Metadata    map[string]string // 元数据 (如 TraceID, 认证信息等)
	Body        []byte            // 已经过 Codec 序列化后的请求体
}

// Response 代表一个抽象的传输层响应.
type Response struct {
	Metadata map[string]string // 响应元数据 (如错误码、耗时等)
	Body     []byte            // 序列化后的响应体
}

// ClientTransport 客户端传输接口.
// 负责建立连接、发送请求、等待回包（或者超时）.
type ClientTransport interface {
	// RoundTrip 完成一次“请求-响应”的全过程.
	// 这一层需要处理：连接复用、多路复用 ID 匹配、超时控制.
	RoundTrip(ctx context.Context, req *Request) (*Response, error)

	// Close 释放连接资源.
	Close() error
}

// Handler 是服务端 Transport 向上层 Server 交回请求的钩子函数.
type Handler func(ctx context.Context, req *Request) (*Response, error)

// ServerTransport 服务端传输接口.
// 负责绑定端口、监听连接、解析协议帧，并调用上层 Handler 处理业务逻辑.
type ServerTransport interface {
	// ListenAndServe 阻塞运行，监听端口并处理请求.
	// 具体实现时，应在内部 goroutine 处理 accept 的连接.
	ListenAndServe(ctx context.Context, handler Handler) error

	// Close 优雅关闭监听器.
	Close() error
}

// 为什么要这么设计：
// 1. 协议中立：Transport 接口不感知底层是 TCP 裸流、HTTP2 还是 QUIC，只要符合“发请求收响应”的语义即可。
// 2. 职责边界：Transport 只负责“搬运二进制数据”和“维护物理连接”，不参与业务对象的编解码。
// 3. 流程解耦：ServerTransport 通过 Handler 这种回调方式，将“如何解析协议”与“如何处理业务”彻底解耦。
