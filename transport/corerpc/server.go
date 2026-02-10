package corerpc

import (
	"context"
	"corerpc/transport"
	"net"
)

// ServerTransport 实现 transport.ServerTransport 接口.
type ServerTransport struct {
	addr string
}

func (s *ServerTransport) ListenAndServe(ctx context.Context, handler transport.Handler) error {
	// 1. net.Listen 启动 TCP 监听.

	// 2. for 循环 Accept 连接.

	// 3. 为每个连接启动 goroutine 处理: handleConn(conn, handler).

	return nil
}

func (s *ServerTransport) handleConn(conn net.Conn, handler transport.Handler) {
	// TODO: 实现连接处理循环
	// 1. 使用 Framer 不断读取 Frame.
	// 2. 将 Frame 转换为 transport.Request.
	// 3. 调用上层 handler(ctx, req) 获得 Response.
	// 4. 将 Response 转换为 Frame 并回写给客户端.
}

func (s *ServerTransport) Close() error {
	// TODO: 关闭监听器
	return nil
}
