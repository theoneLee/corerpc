package server

import (
	"context"
	"corerpc/transport"
)

// Server RPC 服务端核心对象.
type Server struct {
	// 内部维护一个 map[ServiceName]ServiceDesc，用于路由请求.
	// 内部维护多个 Listener，用于支持多协议和端口.
}

// handleRequest 是上层 Server 注入到 Transport 中的核心处理流程.
// 它负责把 Transport 收到的请求“派发”给正确的业务 Service 执行.
func (s *Server) handleRequest(ctx context.Context, req *transport.Request) (*transport.Response, error) {
	// 流程逻辑（作业任务）：
	// 1. 根据 req.ServiceName 在注册表中找到 Service.

	// 2. 根据 req.MethodName 找到具体的 Method 处理函数 (handler).

	// 3. 构建 Filter 核心执行体：
	//    a. 确定该方法的入参结构体 (reqBody) 和出参结构体 (rspBody).
	//    b. 调用接口对应的 Codec.Decode(req.Body, reqBody).
	//    c. 执行真正的业务 Handler(ctx, reqBody, rspBody).
	//    d. 调用 Codec.Encode(rspBody) 得到响应二进制流.

	// 4. 将全局 Filter 链应用到业务方法执行上.

	// 5. 将处理结果包装成 transport.Response 返回.

	return nil, nil // 待实现
}

// 为什么要这么设计：
// 1. 路由抽象：Server 作为一个“分发器”，它不感知协议帧格式，只根据 Transport 提供生成的 Request 字段进行路由。
// 2. 协议无关的业务执行：无论请求是从 TCP、HTTP 还是 gRPC 来的，只要转换成 Request，经过 handleRequest 后的处理逻辑完全归一。
// 3. 强类型安全：虽然 handleRequest 看到的是二进制 Body，但它利用反射或 Stub 生成的代码，在调用业务层前将其转化为了具体的 Go Struct，保证业务方使用体验。
