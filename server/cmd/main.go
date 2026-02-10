package main

/*
L4 (第四层) 协议多路复用器 的实现方案，类似于知名项目 cmux

RPC 请求从发起倒结束的完整生命周期：

业务流转详细步骤：
第一步：初始化与发现 (Bootstrap)
Server 启动，将自己的 IP/Port 注册到 Registry (如 Etcd)。

Client 启动，通过 Discovery 接口拉取目标服务的地址列表，并缓存在本地。

第二步：客户端发起请求 (Outgoing)
用户调用：stub.SayHello(ctx, req)。

拦截器链：执行 Logging -> Tracing -> Timeout 控制。

负载均衡：Balancer 从本地缓存的 Instances 中挑出一个 192.168.1.10:8080。

连接获取：ConnManager 检查连接池，若有长连接则取出，否则创建新连接。

序列化：Codec 根据配置（PB 或 JSON）将 req 转为字节数组。

传输：Transport 加上协议头（Header），通过网络发往服务端。

第三步：服务端处理 (Incoming)
协议识别：Multiplexer 在端口接收到数据，预读前几个字节，判断是 HTTP 还是 Private RPC。

解包：Transport 剥离协议头，取出 Body。

反序列化：Codec 将 Body 转为生成的接口结构体。如果是 HTTP/JSON 进来，此处会利用 PB 的 JSON-To-Proto 工具转换。

路由分发：Dispatcher 根据请求头里的 Method 找到用户注册的 Service。

业务执行：调用用户编写的业务逻辑，获取 resp。

第四步：响应返回 (Return)
错误处理：若业务报错，转换为框架定义的 Status Code。

封包发送：原路返回，客户端 Codec 解码，最终交回给用户。
*/

import (
	"corerpc/server/transport"
	"fmt"
	"io"
	"log" // TODO 替换为框架的log
	"net"
)

// TODO 用于将各个组件使用的demo，将主流程放到这里，后续再根据主流程进行一次抽象。作为server的行为。
func main() {
	// svr := NewServer()
	// err := svr.Serve()
	// if err != nil {
	// 	log.Fatal(err)
	// }

	l, err := net.Listen("tcp", ":8080")
	if err != nil {
		log.Fatalf("listen err:%v", err)
	}
	mux := transport.NewMux(l)

	// 2. 定义matcher (使用高性能 MatchReader API)
	httpListener := mux.MatchReader(func(r io.Reader) bool {
		buf := make([]byte, 4)
		n, _ := io.ReadFull(r, buf)
		if n < 3 {
			return false
		}
		s := string(buf[:n])
		return s[:3] == "GET" || s[:4] == "POST"
	}, "HTTP")

	// todo grpc 协议
	customListener := mux.MatchReader(func(r io.Reader) bool {
		// 只需读取前两个字节判断是否为 HI
		buf := make([]byte, 2)
		n, _ := io.ReadFull(r, buf)
		return n == 2 && string(buf) == "HI"
	}, "custom")

	//3 启动不同的协议的server，然后监听virtualListener的转发
	go func() {
		log.Printf("HTTP Server starting..")

		for {
			conn, _ := httpListener.Accept()
			go func(c net.Conn) {
				defer c.Close()
				fmt.Fprintf(c, "HTTP/1.1 200 OK\r\n\r\nHello http")
			}(conn)
		}
	}()

	go func() {
		fmt.Println("custom server starting..")
		for {
			conn, _ := customListener.Accept()
			go func(c net.Conn) {
				defer c.Close()
				fmt.Fprintf(c, "helloworld custom protocol")

			}(conn)
		}
	}()

	// 启动 mux
	log.Printf("master listener started on :8080")
	mux.Serve()

}

type Server interface {
	Serve() error
}

type BaseServer struct {
	// todo 应该是一个tcp server 监听一个端口，接受conn，然后Multiplexer 提取协议细节，
	// 根据协议将conn移交给真实的server（解包，反序列化，路由分发，业务执行，响应返回）
	//listener net.Listener
}
