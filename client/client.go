package client

import (
	"context"
)

// Client RPC 客户端核心对象.
type Client struct {
	opts *Options // 包含 Codec, Transport, Discovery, Filters 等配置
}

// Invoke 是 RPC 调用的核心流程（业务方调用的 Stub 会最终调用此方法）.
func (c *Client) Invoke(ctx context.Context, method string, req, rsp interface{}) error {
	// 流程逻辑（作业任务）：
	// 1. 从 context 中获取链路元数据.

	// 2. 核心处理函数 (真正的 RPC 调用逻辑).
	handler := func(ctx context.Context, reqBody interface{}, rspBody interface{}) error {
		// a. 通过 naming.Discovery 寻找目标节点 (Node).

		// b. 负载均衡选择一个节点地址.

		// c. 使用 codec.Codec 将 req 编码为 []byte.

		// d. 构造 transport.Request.

		// e. 调用 transport.ClientTransport 发起 RoundTrip 获取 transport.Response.

		// f. 使用 codec.Codec 将 Response.Body 解码回 rsp 对象.

		return nil // 待实现
	}

	// 3. 包装 Filter 链.
	// 将 c.opts.Filters 应用到刚才定义的 handler 上.
	// chain := filter.Chain(c.opts.Filters, handler)

	// 4. 执行链条并返回结果.
	// return chain(ctx, req, rsp)
	return nil
}

// 为什么要这么设计：
// 1. 控制反转 (IoC)：Client 不负责实现具体的“怎么传数据”，而是编排 Transport、Codec 和 Naming 这些“组件”来协同工作。
// 2. 插件式生命周期：通过调用 Invoke 前的过滤链包装，任何新增的治理能力（如限流、熔断）都只需注入一个新的 Filter，而无需修改 Invoke 主流程。
// 3. 性能一致性：所有核心操作（选点、编解、发送）都由组件并发安全地执行。
