package filter

import "context"

// HandleFunc 是过滤器链的核心处理签名.
// req 和 rsp 分别是具体的业务结构体（未序列化前或反序列化后）.
type HandleFunc func(ctx context.Context, req interface{}) (rsp interface{}, err error)

// Filter 过滤器/拦截器函数定义.
// 采用典型的“洋葱模型”或“装饰者模式”.
// next 是链条中的下一个节点.
type Filter func(next HandleFunc) HandleFunc

// Chain 将多个 Filter 组合成一个单一的 HandleFunc.
func Chain(filters []Filter, handler HandleFunc) HandleFunc {
	// 最外层的 Filter 最早开始处理请求，最晚结束处理响应.
	if len(filters) == 0 {
		return handler
	}
	filter := filters[0]
	return func(ctx context.Context, req interface{}) (rsp interface{}, err error) {
		return filter(Chain(filters[1:], handler))(ctx, req)
	}
}

// 为什么要这么设计：
// 1. AOP (面向切面): 允许开发者在不修改业务代码的情况下，注入日志、监控、重试等横切关注点。
// 2. 组件复用：一个通用的 Recovery 或 Logging Filter 可以同时用于客户端和服务端。
// 3. 执行顺序可控：明确的链式调用顺序，保证了某些基础组件（如 Trace）能在业务逻辑执行前就准备好上下文。
