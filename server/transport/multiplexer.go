package transport

import (
	"log"
	"net"
	"time"
)

type Matcher func(data []byte) bool

type registeredProto struct {
	matcher  Matcher
	listener *VirtualListener
	name     string
}

type Mux struct {
	masterListener net.Listener
	protocols      []registeredProto
}

func NewMux(ln net.Listener) *Mux {
	return &Mux{
		masterListener: ln,
		protocols:      make([]registeredProto, 0),
	}
}

func (m *Mux) Match(matcher Matcher, protpName string) net.Listener {
	vln := NewVirtualListener(m.masterListener.Addr())
	m.protocols = append(m.protocols, registeredProto{
		matcher:  matcher,
		listener: vln,
		name:     protpName,
	})
	return vln
}

func (m *Mux) Serve() error {
	for {
		conn, err := m.masterListener.Accept()
		if err != nil {
			log.Fatalf("mux.Serve err:%v", err)
		}
		// 即使嗅探某个连接需要一点时间，也不会卡住后续新连接的接入。
		go m.dispatch(conn)
	}
}

const SniffByte = 256

func (m *Mux) dispatch(conn net.Conn) {
	log.Printf("mux dispatch starting")
	bc := NewBufferedConn(conn)

	// 为嗅探过程设置一个短暂的超时。
	// 这保证了即便数据不匹配或发送太慢，我们也不会永远卡在这里。
	conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))

	var data []byte
	var err error

	// 循环探测数据，直到找到匹配项或超过限制。
	// 步长设为 1 虽慢但最稳健（对于这种协议嗅探场景通常没问题）。
	for n := 1; n <= SniffByte; n++ {
		data, err = bc.Peek(n)
		if err != nil {
			// 如果是超时（Deadline exceeded）或连接关闭，停止嗅探
			log.Printf("mux dispatch peek %d byte stop: %v", n, err)
			break
		}

		for _, proto := range m.protocols {
			if proto.matcher(data) {
				log.Printf("mux dispatch match success: %v, data: %q", proto.name, string(data))
				// 匹配成功，恢复 Deadline
				conn.SetReadDeadline(time.Time{})
				proto.listener.connChan <- bc
				return
			}
		}
	}

	// 没有匹配的协议，关闭连接
	log.Printf("mux dispatch no match, final data: %q", string(data))
	conn.Close()
}
