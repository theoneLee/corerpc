package transport

import (
	"bufio"
	"log"
	"net"
)

// BufferedConn 在于 BufferedConn 继承了 net.Conn 但重写了 Read 方法。
// 当 http.Serve 开始读取连接时，它会先通过 bufio.Reader 读取之前 Peek 留在缓冲区的数据，
// 就像什么都没发生过一样。
type BufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func NewBufferedConn(c net.Conn) *BufferedConn {
	return &BufferedConn{
		Conn:   c,
		reader: bufio.NewReader(c),
	}
}

// Read 优先从缓冲区读取 Peek 过的数据
func (b *BufferedConn) Read(p []byte) (int, error) {
	return b.reader.Read(p)
}

func (b *BufferedConn) Peek(n int) ([]byte, error) {
	return b.reader.Peek(n)
}

// VirtualListener 模拟了 net.Listener
type VirtualListener struct {
	addr     net.Addr
	connChan chan net.Conn
	closed   chan struct{}
}

func NewVirtualListener(addr net.Addr) *VirtualListener {
	return &VirtualListener{
		addr:     addr,
		connChan: make(chan net.Conn, 1024), // 如果该VirtualListener.Accept()没有及时消费，那么会阻塞,最多阻塞1024个连接
		closed:   make(chan struct{}),
	}
}

func (l *VirtualListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.connChan:
		log.Printf("virtualListerner accept conn")
		return c, nil
	case <-l.closed:
		log.Printf("virtualListerner is closed")
		return nil, nil
	}
}

func (l *VirtualListener) Close() error {
	close(l.closed)
	return nil
}
func (l *VirtualListener) Addr() net.Addr {
	return l.addr
}
