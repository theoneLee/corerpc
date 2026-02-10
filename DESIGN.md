# CoreRPC 框架设计文档

## 1. 概述

CoreRPC 是一个生产可用的 Go 语言 RPC 框架，核心设计理念是 **插件化** 和 **接口驱动**。每一个关键组件（传输层、编解码、名字服务、配置中心、过滤器）都通过接口定义，框架提供默认实现的同时允许用户灵活替换。

### 1.1 核心特性

| 特性 | 说明 |
| --- | --- |
| Transport 抽象 | 接口化传输层，默认基于 TCP 的自定义协议，可扩展 gRPC 等 |
| Codec 抽象 | 接口化编解码，默认 Protobuf + JSON 双模式 |
| 名字服务 | 接口化服务发现，默认配置文件，可接入 etcd |
| Filter 链 | 客户端/服务端统一拦截器链 |
| 配置中心 | 接口化配置源，默认文件配置，可接入 etcd |
| 错误码管理 | 区分框架错误与业务错误 |
| 多端口 Server | 同时监听多个端口，各端口可使用不同协议 |
| 热重启 | 基于 fd 传递的 graceful restart |

---

## 2. 整体架构

```
┌─────────────────────────────────────────────────────────────────┐
│                        USER CODE                                │
│                 service.Method(ctx, req) -> rsp                 │
├─────────────────────────────────────────────────────────────────┤
│                                                                 │
│  ┌──────────┐         ┌──────────┐         ┌──────────┐        │
│  │  Client   │ ◄────► │  Server   │ ◄────► │  Server   │       │
│  │  Stub     │        │  Stub     │        │  Stub     │       │
│  └────┬─────┘        └────┬─────┘        └────┬─────┘       │
│       │                    │                    │              │
│  ┌────▼────────────────────▼────────────────────▼────────┐    │
│  │                   Filter Chain                         │    │
│  │  [Recovery] -> [Logging] -> [Tracing] -> [Metrics]     │    │
│  └────────────────────────┬──────────────────────────────┘    │
│                           │                                    │
│  ┌────────────────────────▼──────────────────────────────┐    │
│  │                     Codec                              │    │
│  │              Serialize / Deserialize                    │    │
│  └────────────────────────┬──────────────────────────────┘    │
│                           │                                    │
│  ┌────────────────────────▼──────────────────────────────┐    │
│  │                   Transport                            │    │
│  │            TCP / HTTP / gRPC / ...                     │    │
│  └───────────────────────────────────────────────────────┘    │
│                                                                 │
│  ┌───────────┐  ┌───────────┐  ┌───────────┐                  │
│  │  Naming    │  │  Config    │  │  Errs      │                  │
│  │  Service   │  │  Center    │  │  Manager   │                  │
│  └───────────┘  └───────────┘  └───────────┘                  │
└─────────────────────────────────────────────────────────────────┘
```

---

## 3. 目录结构

```
corerpc/
├── go.mod
├── DESIGN.md                    # 本设计文档
│
├── errs/                        # 错误码管理
│   └── errs.go
│
├── codec/                       # 编解码层
│   ├── codec.go                 # Codec 接口定义
│   ├── protobuf.go              # Protobuf 实现
│   └── json.go                  # JSON 实现 (pb-json)
│
├── transport/                   # 传输层
│   ├── transport.go             # Transport 接口定义
│   └── corerpc/                 # 自定义 TCP 协议实现
│       ├── protocol.go          # 协议帧定义
│       ├── client_transport.go  # 客户端传输
│       ├── server_transport.go  # 服务端传输
│       └── framer.go            # 帧读写器
│
├── filter/                      # 过滤器/拦截器
│   ├── filter.go                # Filter 接口与链式调用
│   ├── recovery.go              # Panic 恢复
│   └── logging.go               # 日志记录
│
├── naming/                      # 名字服务
│   ├── naming.go                # Naming 接口定义
│   ├── static.go                # 配置文件静态解析实现
│   └── etcd/                    # etcd 实现 (可选)
│       └── etcd.go
│
├── config/                      # 配置中心
│   ├── config.go                # Config 接口定义
│   ├── file.go                  # 文件配置实现
│   └── etcd/                    # etcd 配置实现 (可选)
│       └── etcd.go
│
├── client/                      # 客户端
│   ├── client.go                # Client 核心逻辑
│   └── options.go               # 客户端选项
│
├── server/                      # 服务端
│   ├── server.go                # Server 核心逻辑 (多端口)
│   ├── service.go               # Service 注册
│   ├── options.go               # 服务端选项
│   └── graceful.go              # 热重启
│
└── examples/                    # 使用示例
    ├── helloworld/
    │   ├── proto/
    │   │   └── hello.proto
    │   ├── server/
    │   │   └── main.go
    │   └── client/
    │       └── main.go
    └── ...
```

---

## 4. 一次 RPC 调用的完整流程

```mermaid
sequenceDiagram
    participant App as 业务代码
    participant CS as Client Stub
    participant CF as Client Filters
    participant CC as Client Codec
    participant CT as Client Transport
    participant ST as Server Transport
    participant SC as Server Codec
    participant SF as Server Filters
    participant SS as Server Stub
    participant Svc as Service Handler

    App->>CS: client.Call(ctx, req)
    CS->>CF: 执行客户端过滤器链
    CF->>CC: Codec.Encode(req) → 序列化请求体
    CC->>CT: Transport.Send(frame) → 发送到网络
    CT->>ST: TCP 连接传输二进制帧
    ST->>SC: Codec.Decode(frame) → 反序列化请求体
    SC->>SF: 执行服务端过滤器链
    SF->>SS: 路由到目标 Service.Method
    SS->>Svc: 调用业务 Handler
    Svc-->>SS: 返回 rsp
    SS-->>SF: 过滤器链后处理
    SF-->>SC: Codec.Encode(rsp) → 序列化响应体
    SC-->>ST: Transport.Send(frame)
    ST-->>CT: TCP 返回响应帧
    CT-->>CC: Codec.Decode(frame) → 反序列化响应体
    CC-->>CF: 过滤器链后处理
    CF-->>CS: 返回结果
    CS-->>App: return rsp, err
```

---

## 5. 核心接口定义

### 5.1 Transport 层

Transport 是传输层的核心抽象，屏蔽底层协议细节。

```go
package transport

import "context"

// Request 代表一个传输层请求
type Request struct {
    ServiceName string            // 目标服务名
    MethodName  string            // 目标方法名
    Metadata    map[string]string // 元数据 (透传字段、链路追踪等)
    Body        []byte            // 经过 Codec 序列化后的请求体
}

// Response 代表一个传输层响应
type Response struct {
    Metadata map[string]string // 响应元数据
    Body     []byte            // 经过 Codec 序列化后的响应体
}

// ClientTransport 客户端传输接口
type ClientTransport interface {
    // RoundTrip 发送请求并等待响应（一次完整的请求-响应往返）
    RoundTrip(ctx context.Context, req *Request) (*Response, error)
    // Close 关闭传输连接
    Close() error
}

// Handler 服务端处理函数，由上层 Server 提供
type Handler func(ctx context.Context, req *Request) (*Response, error)

// ServerTransport 服务端传输接口
type ServerTransport interface {
    // ListenAndServe 启动监听并处理请求
    ListenAndServe(ctx context.Context, handler Handler) error
    // Close 优雅关闭
    Close() error
}
```

**设计要点：**
- `ClientTransport` 使用 `RoundTrip` 模式（参考 `net/http`），语义清晰
- `ServerTransport` 接收一个 `Handler` 函数，将收到的请求分发给上层处理
- `Request/Response` 中的 `Body` 是已经过 Codec 序列化的字节流，Transport 不感知业务数据格式

### 5.2 CoreRPC 自定义协议帧格式

```
┌─────────────────────────────────────────────────────────────┐
│                    CoreRPC Protocol Frame                    │
├──────────┬──────────┬──────────┬──────────┬─────────────────┤
│  Magic   │ Version  │  Type    │ Codec ID │  Request ID     │
│  2 bytes │  1 byte  │  1 byte  │  1 byte  │  4 bytes        │
├──────────┴──────────┴──────────┴──────────┴─────────────────┤
│               Metadata Length (4 bytes)                      │
├─────────────────────────────────────────────────────────────┤
│                   Metadata (变长)                            │
│   格式: key1\0value1\0key2\0value2\0                         │
├─────────────────────────────────────────────────────────────┤
│                Body Length (4 bytes)                         │
├─────────────────────────────────────────────────────────────┤
│                   Body (变长)                                │
│            Codec 序列化后的业务数据                            │
└─────────────────────────────────────────────────────────────┘
```

| 字段 | 大小 | 说明 |
|------|------|------|
| Magic | 2 bytes | 魔数 `0xCF` `0x52`（CR = CoreRpc），用于快速校验 |
| Version | 1 byte | 协议版本号，当前为 `0x01` |
| Type | 1 byte | 帧类型：`0x01`=Request, `0x02`=Response, `0x03`=Heartbeat |
| Codec ID | 1 byte | 编解码类型：`0x01`=Protobuf, `0x02`=JSON |
| Request ID | 4 bytes | 请求唯一标识，用于多路复用匹配请求与响应 |
| Metadata Len | 4 bytes | Metadata 部分的字节长度 |
| Metadata | 变长 | 键值对，null 字节分隔 |
| Body Len | 4 bytes | Body 部分的字节长度 |
| Body | 变长 | 序列化后的业务数据 |

**总固定头部大小 = 2 + 1 + 1 + 1 + 4 + 4 + 4 = 17 bytes**

### 5.3 Codec 层

```go
package codec

// Codec 编解码接口
type Codec interface {
    // Encode 将业务对象序列化为字节流
    Encode(v interface{}) ([]byte, error)
    // Decode 将字节流反序列化为业务对象
    Decode(data []byte, v interface{}) error
    // Name 返回编解码器名称（如 "protobuf", "json"）
    Name() string
}
```

**默认实现：**

| 实现 | 说明 |
|------|------|
| `ProtobufCodec` | 使用 `proto.Marshal/Unmarshal`，高性能二进制序列化 |
| `JSONCodec` | 使用 `protojson.Marshal/Unmarshal`，兼容 HTTP 调用 |

**关键设计：** 使用 `protojson`（而非标准 `encoding/json`），这样即使是 JSON 模式，也是基于 protobuf message 定义的，保证了 corerpc 自定义协议客户端和 HTTP 客户端看到的数据结构完全一致。

### 5.4 Filter 链

```go
package filter

import "context"

// HandleFunc 代表最终的处理函数
type HandleFunc func(ctx context.Context, req interface{}, rsp interface{}) error

// Filter 过滤器函数签名
// 接收下一个处理函数 next，返回一个包装后的处理函数
type Filter func(next HandleFunc) HandleFunc

// Chain 将多个 Filter 组合成链式调用
// 执行顺序: filters[0] -> filters[1] -> ... -> handler
func Chain(filters []Filter, handler HandleFunc) HandleFunc {
    // 从后往前包装，使得 filters[0] 最先执行
    h := handler
    for i := len(filters) - 1; i >= 0; i-- {
        h = filters[i](h)
    }
    return h
}
```

**使用示例：**
```go
// Recovery Filter
func Recovery() Filter {
    return func(next HandleFunc) HandleFunc {
        return func(ctx context.Context, req interface{}, rsp interface{}) (err error) {
            defer func() {
                if r := recover(); r != nil {
                    err = errs.New(errs.FrameworkError, errs.CodeServerPanic,
                        fmt.Sprintf("panic recovered: %v", r))
                }
            }()
            return next(ctx, req, rsp)
        }
    }
}
```

**设计要点：**
- 采用洋葱模型（类似 gRPC Interceptor），每个 Filter 可以在调用 `next` 前后插入逻辑
- 客户端和服务端使用同一套 Filter 接口，复用 Recovery、Logging 等通用过滤器

### 5.5 Naming 名字服务

```go
package naming

// Node 代表一个服务节点
type Node struct {
    Address  string            // ip:port
    Weight   int               // 权重，用于负载均衡
    Metadata map[string]string // 节点元数据
}

// Discovery 服务发现接口
type Discovery interface {
    // Resolve 解析服务名，返回该服务的所有可用节点
    Resolve(serviceName string) ([]*Node, error)
}

// Registrar 服务注册接口（服务端使用）
type Registrar interface {
    // Register 注册服务节点
    Register(serviceName string, node *Node) error
    // Deregister 注销服务节点
    Deregister(serviceName string, node *Node) error
}
```

**默认实现：**
- `StaticDiscovery`：从配置文件中读取固定的 `ip:port` 列表
- `EtcdDiscovery`（可选）：从 etcd 动态获取节点列表，支持 Watch 变更

### 5.6 Config 配置中心

```go
package config

// Config 配置接口
type Config interface {
    // Load 加载配置到目标结构体
    Load(opts ...LoadOption) error
    // Get 获取指定 key 的配置值
    Get(key string) (string, error)
    // Watch 监听配置变更（可选能力）
    Watch(key string, callback func(key, value string)) error
    // Unmarshal 将配置反序列化到结构体
    Unmarshal(v interface{}) error
}

// LoadOption 配置加载选项
type LoadOption func(*LoadOptions)

type LoadOptions struct {
    Path   string // 配置文件路径
    Format string // 配置格式 (yaml/json/toml)
}
```

**默认实现：**
- `FileConfig`：读取本地 YAML/JSON 配置文件
- `EtcdConfig`（可选）：从 etcd 读取配置，支持热更新

**框架全局配置结构示例：**
```yaml
# corerpc.yaml
server:
  services:
    - name: "helloworld.Greeter"
      listeners:
        - address: ":8080"
          protocol: "corerpc"   # 自定义TCP协议
        - address: ":8081"
          protocol: "http"      # HTTP协议
  filters:
    - "recovery"
    - "logging"

client:
  services:
    - name: "helloworld.Greeter"
      target: "static://127.0.0.1:8080"  # 名字服务寻址
      filters:
        - "logging"
      timeout: 1000  # ms
```

### 5.7 错误码管理 (errs)

```go
package errs

// ErrorType 错误类型
type ErrorType int

const (
    FrameworkError ErrorType = 1  // 框架错误
    BusinessError  ErrorType = 2  // 业务错误
)

// 框架错误码范围: 1-999
// 业务错误码范围: 1000+
const (
    // --- 框架错误码 ---
    CodeSuccess         = 0
    CodeUnknown         = 1
    CodeTimeout         = 2
    CodeConnectFail     = 3
    CodeEncodeFail      = 4
    CodeDecodeFail      = 5
    CodeServiceNotFound = 6
    CodeMethodNotFound  = 7
    CodeServerPanic     = 8
    CodeServerOverload  = 9
    CodeClientCanceled  = 10
    CodeServerClosed    = 11
)

// Error RPC 错误
type Error struct {
    Type    ErrorType
    Code    int
    Message string
}

func (e *Error) Error() string {
    return fmt.Sprintf("[%d] type:%d code:%d msg:%s", e.Type, e.Code, e.Message)
}

// New 创建新错误
func New(errType ErrorType, code int, msg string) *Error {
    return &Error{Type: errType, Code: code, Message: msg}
}

// Is 判断错误类型
func Is(err error, code int) bool {
    var e *Error
    if errors.As(err, &e) {
        return e.Code == code
    }
    return false
}
```

**设计要点：**
- 框架错误码 `1-999`，业务错误码 `1000+`，互不冲突
- 错误通过协议帧的 Metadata 透传，确保客户端能区分错误来源
- 实现标准 `error` 接口，兼容 Go 错误处理惯例

### 5.8 Client

```go
package client

import "context"

// Client RPC 客户端
type Client struct {
    opts *Options
}

// Options 客户端选项
type Options struct {
    ServiceName string           // 目标服务名
    Discovery   naming.Discovery // 名字服务
    Codec       codec.Codec      // 编解码器
    Filters     []filter.Filter  // 过滤器链
    Timeout     time.Duration    // 超时时间
    // Transport 工厂函数，根据地址创建传输连接
    TransportFactory func(addr string) (transport.ClientTransport, error)
}

type Option func(*Options)

// New 创建客户端
func New(opts ...Option) *Client { ... }

// Invoke 发起 RPC 调用
func (c *Client) Invoke(ctx context.Context, method string, req, rsp interface{}) error {
    // 1. 通过 Discovery 解析目标地址
    // 2. 通过 Codec 序列化 req
    // 3. 执行 Client Filter 链
    // 4. 通过 Transport 发送请求
    // 5. 通过 Codec 反序列化 rsp
    // 6. 返回结果
}
```

### 5.9 Server

```go
package server

// Server 核心服务器，支持同时运行多个 Listener
type Server struct {
    opts      *Options
    services  map[string]*ServiceDesc // 注册的服务
    listeners []*Listener             // 多端口监听器
    mu        sync.Mutex
}

// Listener 单个监听端口
type Listener struct {
    Address   string                    // 监听地址
    Transport transport.ServerTransport // 该端口使用的传输协议
}

// ServiceDesc 服务描述
type ServiceDesc struct {
    ServiceName string
    Methods     map[string]*MethodDesc
}

// MethodDesc 方法描述
type MethodDesc struct {
    MethodName string
    Handler    func(ctx context.Context, req []byte) ([]byte, error)
}

// Options 服务端选项
type Options struct {
    Config  config.Config    // 配置源
    Filters []filter.Filter  // 全局过滤器
}

// New 创建 Server
func New(opts ...Option) *Server { ... }

// RegisterService 注册服务
func (s *Server) RegisterService(desc *ServiceDesc) { ... }

// AddListener 添加监听端口
func (s *Server) AddListener(l *Listener) { ... }

// Serve 启动所有 Listener
func (s *Server) Serve() error {
    // 1. 加载配置
    // 2. 启动所有 Listener (每个在独立 goroutine)
    // 3. 监听信号用于热重启/优雅退出
}

// GracefulStop 优雅停止
func (s *Server) GracefulStop() error { ... }
```

---

## 6. 多端口与多协议

Server 支持同时绑定多个端口，每个端口可使用不同的 `ServerTransport` 实现。

```mermaid
graph LR
    S[Server] --> L1[":8080 corerpc (TCP)"]
    S --> L2[":8081 HTTP"]
    S --> L3[":8082 gRPC"]
    L1 --> SVC[Service Registry]
    L2 --> SVC
    L3 --> SVC
```

**实现要点：**
- 每个 `Listener` 独立启动一个 `ServerTransport`
- 所有 `Listener` 共享同一个 `ServiceDesc` 注册表
- 不同传输协议在 `Handler` 层面会将请求统一转换成 `transport.Request`

---

## 7. 热重启 (Graceful Restart)

热重启基于 Unix `fork + exec + fd 传递` 实现：

```mermaid
sequenceDiagram
    participant Old as 旧进程
    participant OS as 操作系统
    participant New as 新进程

    Old->>Old: 收到 SIGUSR2 信号
    Old->>Old: 获取所有 listener 的 fd
    Old->>OS: fork + exec 新进程, 传递 fd 列表
    OS->>New: 启动新进程
    New->>New: 从 fd 恢复 listener
    New->>New: 开始接受新连接
    New-->>Old: 通知就绪 (SIGTERM)
    Old->>Old: 停止接受新连接
    Old->>Old: 等待存量请求处理完毕
    Old->>Old: 退出
```

**核心步骤：**
1. 旧进程收到 `SIGUSR2`，将所有 listener fd 通过环境变量传递给子进程
2. 新进程启动后，通过 `os.NewFile` 从 fd 恢复 `net.Listener`
3. 新进程就绪后向旧进程发送 `SIGTERM`
4. 旧进程进入 graceful shutdown：停止 accept，等待在途请求完成，然后退出

---

## 8. 各组件交互关系

```mermaid
graph TD
    Config[Config 配置中心] -->|加载全局配置| Server
    Config -->|加载客户端配置| Client

    Server -->|注册服务到| Registrar[Naming.Registrar]
    Client -->|服务发现| Discovery[Naming.Discovery]

    Client -->|序列化/反序列化| Codec
    Server -->|序列化/反序列化| Codec

    Client -->|发送请求| CT[ClientTransport]
    Server -->|监听请求| ST[ServerTransport]

    Client -->|请求过滤| CF[Client Filters]
    Server -->|请求过滤| SF[Server Filters]

    Errs[errs 错误码] -->|框架错误| Server
    Errs -->|框架错误| Client
    Errs -->|业务错误| UserCode[业务代码]
```

---

## 9. 实现优先级与阶段规划

### Phase 1: 核心骨架（MVP）
- [x] 项目初始化与目录结构
- [ ] `errs` - 错误码定义
- [ ] `codec` - Codec 接口 + Protobuf/JSON 实现
- [ ] `transport` - Transport 接口 + CoreRPC TCP 协议实现
- [ ] `filter` - Filter 接口 + Chain + Recovery
- [ ] `server` - 基础 Server（单端口）
- [ ] `client` - 基础 Client
- [ ] `examples/helloworld` - 端到端示例

### Phase 2: 服务治理
- [ ] `naming` - Naming 接口 + StaticDiscovery
- [ ] `config` - Config 接口 + FileConfig
- [ ] 多端口 Server
- [ ] HTTP 协议 Transport 实现
- [ ] Logging Filter

### Phase 3: 生产增强
- [ ] 热重启 (Graceful Restart)
- [ ] etcd 名字服务实现
- [ ] etcd 配置中心实现
- [ ] Tracing / Metrics Filter
- [ ] 连接池管理

### Phase 4: 代码生成（低优先级）
- [ ] protoc 插件：生成 Client/Server Stub 代码

---

## 10. 关键实现细节补充

### 10.1 连接管理

客户端需要连接池来复用 TCP 连接，避免频繁创建/销毁连接的开销：
- 每个目标地址维护一个连接池
- 支持连接空闲超时自动回收
- 支持最大连接数限制

### 10.2 超时控制

全链路基于 `context.Context` 实现超时控制：
- 客户端通过 `context.WithTimeout` 设置整体超时
- Transport 层遵循 ctx 的 deadline 进行网络 I/O
- 服务端 Handler 继承客户端传递的超时信息（通过 Metadata 透传剩余超时时间）

### 10.3 多路复用

CoreRPC TCP 协议支持单连接多路复用：
- 每个请求分配唯一 `RequestID`
- 客户端维护 `map[uint32]chan *Response` 做请求-响应匹配
- 服务端并发处理多个请求，响应携带对应 `RequestID`

### 10.4 序列化协商

通过协议帧中的 `Codec ID` 字段，客户端和服务端可以协商使用哪种序列化格式：
- `0x01` = Protobuf（默认，高性能）
- `0x02` = JSON（兼容 HTTP 调试）

服务端根据请求帧的 Codec ID 选择对应的 Codec 进行解码，响应帧也使用相同的 Codec ID 编码。
