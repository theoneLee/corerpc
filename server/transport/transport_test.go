package transport

import (
	"io"
	"log"
	"net"
	"testing"
	"time"
)

// 测试 BufferedConn 的无损读取特性
func TestBufferedConn_LosslessRead(t *testing.T) {
	// 使用 net.Pipe 模拟网络连接
	client, server := net.Pipe()
	defer client.Close()

	testData := []byte("HELLO WORLD")

	go func() {
		client.Write(testData)
	}()

	bc := NewBufferedConn(server)

	// 1. 先 Peek 5 个字节
	peeked, err := bc.Peek(5)
	if err != nil {
		t.Fatalf("Peek failed: %v", err)
	}
	if string(peeked) != "HELLO" {
		t.Errorf("Expected HELLO, got %s", string(peeked))
	}

	// 2. 再 Read 全部数据
	buf := make([]byte, len(testData))
	n, err := io.ReadFull(bc, buf)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}

	// 验证 Read 出来的数据是否包含了 Peek 过的数据
	if string(buf[:n]) != string(testData) {
		t.Errorf("Data loss! Expected %s, got %s", string(testData), string(buf[:n]))
	}
}

// 测试 Mux 的分发逻辑
func TestMux_Dispatch(t *testing.T) {
	// 启动一个真实的本地临时监听器
	ln, err := net.Listen("tcp", "127.0.0.1:10001")
	if err != nil {
		t.Fatal(err)
	}
	mux := NewMux(ln)

	// 注册两个协议
	httpL := mux.Match(func(data []byte) bool {
		return len(data) >= 3 && string(data[:3]) == "GET"
	}, "HTTP")
	customL := mux.Match(func(data []byte) bool {
		return len(data) >= 2 && string(data[:2]) == "HI"
	}, "custom")

	// 启动 Mux 服务
	go mux.Serve()
	log.Printf("1111111")

	go func() {
		for {
			// 虚拟监听器应该能监听到
			accepted, err := httpL.Accept()
			if err != nil {
				log.Printf("httpL.Accept err: %v", err)
				return
			}
			log.Printf("httpL.Accept success")

			buf := make([]byte, 3)
			io.ReadFull(accepted, buf)
			if string(buf) != "GET" {
				t.Errorf("Expected GET, got %s", string(buf))
			}
			accepted.Close()
		}
	}()

	go func() {
		for {
			accepted, err := customL.Accept()
			if err != nil {
				log.Printf("customL.Accept err: %v", err)
				return
			}
			log.Printf("customL.Accept success")
			buf := make([]byte, 2)
			io.ReadFull(accepted, buf)
			if string(buf) != "HI" {
				t.Errorf("Expected HI, got %s", string(buf))
			}
			accepted.Close()
		}
	}()

	log.Printf("22222")

	t.Run("Match HTTP", func(t *testing.T) {
		// 模拟客户端发送 HTTP 请求
		conn, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Errorf("dial err %v", err)
		}
		conn.Write([]byte("GET /index.html HTTP/1.1\r\n"))
		// rsp := make([]byte, 1024)
		// n, _ := conn.Read(rsp)
		// t.Logf("http rsp:%s", string(rsp[:n]))
		time.Sleep(time.Second)
	})

	t.Run("Match Custom", func(t *testing.T) {
		// 模拟客户端发送自定义协议
		conn, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Errorf("dial err %v", err)
		}
		conn.Write([]byte("HI SERVER"))
		// rsp := make([]byte, 1024)
		// n, _ := conn.Read(rsp)
		// t.Logf("custom rsp:%s", string(rsp[:n]))
		time.Sleep(time.Second)
	})

	t.Run("No Match", func(t *testing.T) {
		// 发送一个都不匹配的协议
		conn, _ := net.Dial("tcp", ln.Addr().String())
		conn.Write([]byte("UNKNOWN"))

		// 这里的连接应该被 Mux 丢弃，连接会自动断开
		done := make(chan bool)
		go func() {
			buf := make([]byte, 1)
			_, err := conn.Read(buf)
			if err == io.EOF {
				done <- true
			}
		}()

		select {
		case <-done:
			// 成功：连接被关闭了
		case <-time.After(1000 * time.Millisecond):
			t.Error("Connection should have been closed by mux")
		}
	})

	time.Sleep(time.Second)
}

// 测试虚拟监听器的关闭行为
func TestVirtualListener_Close(t *testing.T) {
	vln := NewVirtualListener(&net.TCPAddr{})

	go func() {
		time.Sleep(50 * time.Millisecond)
		vln.Close()
	}()

	_, err := vln.Accept()
	if err != nil {
		t.Errorf("Accept should return nil error (and nil conn) after close, got %v", err)
	}
}
