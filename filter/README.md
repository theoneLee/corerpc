
TODO
拦截器/中间件机制 (Middleware/Interceptors).

类似于 gin 或 gRPC 的中间件链，用于统一处理：

日志记录 (Logging)：记录每次请求的入参、出参、耗时。

链路追踪 (Tracing)：支持 OpenTelemetry 或 Zipkin，追踪跨服务的调用链。

指标监控 (Metrics)：收集 QPS、错误率、响应时间分布（P99/P95）。

异常恢复 (Recovery)：捕获 Panic，防止单个请求崩溃导致整个进程退出。