package corerpc

import (
	"context"
	"corerpc/transport"
	"net"
	"sync"
)

// ClientTransport 实现 transport.ClientTransport 接口.
type ClientTransport struct {
	conn net.Conn

	// seq 用于递增生成请求 ID
	seq uint32
	// pending 维护正在处理中的请求，用于多路复用响应匹配
	pending map[uint32]chan *Frame
	mu      sync.Mutex
}

func (t *ClientTransport) RoundTrip(ctx context.Context, req *transport.Request) (*transport.Response, error) {
	// TODO: 核心逻辑实现
	// 1. 序列化 Metadata 为二进制（提示：自定义简单的键值对协议，如 key\0value\0）.

	// 2. 分配 Seq (RequestID).

	// 3. 构建 Frame 并通过 Framer 发送.

	// 4. 创建一个 chan 放入 pending map.

	// 5. 使用 select 等代响应 chan 或 ctx.Done (超时反馈).

	// 6. 收到响应后解析 Response 返回.
	return nil, nil
}

// readLoop 应该在连接建立后启动一个后台 goroutine.
// 它不断运行 Framer.ReadFrame()，并将收到的响应通过 Seq 匹配分发到相应的 chan 中.
func (t *ClientTransport) readLoop() {
	// TODO: 实现响应分发逻辑
}

func (t *ClientTransport) Close() error {
	return t.conn.Close()
}
