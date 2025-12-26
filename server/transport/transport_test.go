package transport

import (
	"io"
	"log"
	"net"
	"testing"
	"time"
)

// 测试 SniffConn 的无损读取特性
func TestSniffConn_LosslessRead(t *testing.T) {
	// 使用 net.Pipe 模拟网络连接
	client, server := net.Pipe()
	defer client.Close()

	testData := []byte("HELLO WORLD")

	go func() {
		client.Write(testData)
	}()

	sc := &SniffConn{Conn: server}

	// 1. 嗅探阶段：通过 sniffReader 读取 5 个字节
	reader := sc.newSniffReader()
	peeked := make([]byte, 5)
	n, err := io.ReadFull(reader, peeked)
	if err != nil {
		t.Fatalf("Sniff read failed: %v", err)
	}
	if string(peeked[:n]) != "HELLO" {
		t.Errorf("Expected HELLO, got %s", string(peeked[:n]))
	}

	// 2. 再通过 SniffConn.Read 读取全部数据（应包含已嗅探的数据）
	buf := make([]byte, len(testData))
	n, err = io.ReadFull(sc, buf)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}

	// 验证 Read 出来的数据是否包含了嗅探过的数据
	if string(buf[:n]) != string(testData) {
		t.Errorf("Data loss! Expected %s, got %s", string(testData), string(buf[:n]))
	}
}

// 测试 Mux 的分发逻辑
func TestMux_Dispatch(t *testing.T) {
	// 启动一个真实的本地临时监听器
	ln, err := net.Listen("tcp", "127.0.0.1:0") // 使用 :0 自动分配端口
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	mux := NewMux(ln)

	// 注册两个协议（使用兼容的 BytesMatcher API）
	httpL := mux.Match(func(data []byte) bool {
		return len(data) >= 3 && string(data[:3]) == "GET"
	}, "HTTP")
	customL := mux.Match(func(data []byte) bool {
		return len(data) >= 2 && string(data[:2]) == "HI"
	}, "custom")

	// 启动 Mux 服务
	go mux.Serve()
	log.Printf("Mux started on %s", ln.Addr())

	httpMatched := make(chan bool, 1)
	customMatched := make(chan bool, 1)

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
			httpMatched <- true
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
			customMatched <- true
		}
	}()

	t.Run("Match HTTP", func(t *testing.T) {
		// 模拟客户端发送 HTTP 请求
		conn, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatalf("dial err %v", err)
		}
		defer conn.Close()
		conn.Write([]byte("GET /index.html HTTP/1.1\r\n"))

		select {
		case <-httpMatched:
			// 成功匹配
		case <-time.After(2 * time.Second):
			t.Error("HTTP should have been matched")
		}
	})

	t.Run("Match Custom", func(t *testing.T) {
		// 模拟客户端发送自定义协议
		conn, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatalf("dial err %v", err)
		}
		defer conn.Close()
		conn.Write([]byte("HI SERVER"))

		select {
		case <-customMatched:
			// 成功匹配
		case <-time.After(2 * time.Second):
			t.Error("Custom protocol should have been matched")
		}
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
		case <-time.After(2 * time.Second):
			t.Error("Connection should have been closed by mux")
		}
	})
}

// 测试高性能 MatchReader API
func TestMux_MatchReader(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	mux := NewMux(ln)

	// 使用高性能 io.Reader 风格的 matcher
	// 只读取需要的字节数
	httpL := mux.MatchReader(func(r io.Reader) bool {
		buf := make([]byte, 3)
		n, _ := io.ReadFull(r, buf)
		return n == 3 && string(buf) == "GET"
	}, "HTTP")

	go mux.Serve()

	matched := make(chan bool, 1)
	go func() {
		accepted, err := httpL.Accept()
		if err != nil {
			return
		}
		// 验证可以读取完整数据
		buf := make([]byte, 26)
		n, _ := io.ReadFull(accepted, buf)
		if string(buf[:n]) == "GET /index.html HTTP/1.1\r\n" {
			matched <- true
		}
		accepted.Close()
	}()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Write([]byte("GET /index.html HTTP/1.1\r\n"))

	select {
	case <-matched:
		// OK
	case <-time.After(2 * time.Second):
		t.Error("Should have matched with MatchReader")
	}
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
