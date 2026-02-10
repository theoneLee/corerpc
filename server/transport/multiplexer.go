package transport

import (
	"io"
	"log"
	"net"
	"time"
)

// Matcher 使用 io.Reader 接口，让 matcher 自己决定读取多少字节
// 这是 cmux 风格的高性能实现
type Matcher func(r io.Reader) bool

// BytesMatcher 兼容旧的 []byte 签名的 matcher
type BytesMatcher func(data []byte) bool

type registeredProto struct {
	matcher  Matcher
	listener *VirtualListener
	name     string
}

type Mux struct {
	masterListener net.Listener
	protocols      []registeredProto
	readTimeout    time.Duration
}

func NewMux(ln net.Listener) *Mux {
	return &Mux{
		masterListener: ln,
		protocols:      make([]registeredProto, 0),
		readTimeout:    500 * time.Millisecond, // 默认嗅探超时
	}
}

// SetReadTimeout 设置嗅探超时时间
func (m *Mux) SetReadTimeout(t time.Duration) {
	m.readTimeout = t
}

// Match Deprecated 注册一个使用 []byte 签名的匹配器（兼容旧API）
func (m *Mux) Match(matcher BytesMatcher, protoName string) net.Listener {
	// 包装为 io.Reader 风格的 matcher
	wrapped := func(r io.Reader) bool {
		buf := make([]byte, SniffByte)
		n, _ := r.Read(buf)
		if n == 0 {
			return false
		}
		return matcher(buf[:n])
	}
	return m.MatchReader(wrapped, protoName)
}

// MatchReader 注册一个使用 io.Reader 签名的匹配器（高性能API）
func (m *Mux) MatchReader(matcher Matcher, protoName string) net.Listener {
	vln := NewVirtualListener(m.masterListener.Addr())
	m.protocols = append(m.protocols, registeredProto{
		matcher:  matcher,
		listener: vln,
		name:     protoName,
	})
	return vln
}

func (m *Mux) Serve() error {
	for {
		conn, err := m.masterListener.Accept()
		if err != nil {
			log.Printf("mux.Serve err:%v", err)
			return err
		}
		// 即使嗅探某个连接需要一点时间，也不会卡住后续新连接的接入。
		go m.dispatch(conn)
	}
}

func (m *Mux) dispatch(conn net.Conn) {
	log.Printf("mux dispatch starting")
	sc := &SniffConn{Conn: conn}

	// 设置嗅探超时
	if m.readTimeout > 0 {
		conn.SetReadDeadline(time.Now().Add(m.readTimeout))
	}

	// 遍历所有协议，按注册顺序优先匹配
	for _, proto := range m.protocols {
		// 每次匹配前重置嗅探位置，让 matcher 从头读取
		reader := sc.newSniffReader()

		if proto.matcher(reader) {
			log.Printf("mux dispatch match success: %s, data: %q", proto.name, string(sc.SniffedData()))
			// 匹配成功，清除超时
			conn.SetReadDeadline(time.Time{})
			proto.listener.connChan <- sc
			return
		}
	}

	// 没有匹配的协议，关闭连接
	log.Printf("mux dispatch no match, final data: %q", string(sc.SniffedData()))
	conn.Close()
}
