package naming

// Node 代表一个物理的服务节点.
type Node struct {
	Address  string            // 访问地址, 如 "127.0.0.1:8080"
	Weight   int               // 权重 (用于负载均衡)
	Metadata map[string]string // 扩展信息 (如版本号、环境标记)
}

// Discovery 服务发现接口，供客户端使用.
type Discovery interface {
	// Resolve 解析服务名，获取当前活跃的节点列表.
	// 实现时应考虑缓存一致性：是每次查还是监听更新(Watch).
	Resolve(serviceName string) ([]*Node, error)
}

// Registrar 服务注册接口，供服务端启动时使用.
type Registrar interface {
	// Register 注册节点信息.
	Register(serviceName string, node *Node) error

	// Deregister 服务下线或进程退出时注销节点.
	Deregister(serviceName string, node *Node) error
}

// 为什么要这么设计：
// 1. 环境屏蔽：业务方通过 ServiceName 调用，不感知具体的 IP，方便环境迁移和动态扩缩容。
// 2. 高可用：Registrar 和 Discovery 配合，可以实现实时的节点上下线感知。
// 3. 负载均衡前提：有了 Node 列表和 Metadata，上层才能进行加权轮询、最小活跃数等复杂的 LB 算法。
