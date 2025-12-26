package transport

import (
	"io"
	"log"
	"net"
)

const SniffByte = 256

// SniffConn 封装连接，支持嗅探后重放数据
type SniffConn struct {
	net.Conn
	buf    []byte // 嗅探过程中缓存的数据
	readN  int    // buf中已被上层 Read 消费的位置
	sniffN int    // 嗅探时读取到的位置
}

func (c *SniffConn) Read(p []byte) (int, error) {
	// 优先从缓冲区读取已嗅探的数据
	if c.readN < len(c.buf) {
		n := copy(p, c.buf[c.readN:])
		c.readN += n
		return n, nil
	}
	return c.Conn.Read(p)
}

// sniffReader 用于嗅探阶段读取，供 Matcher 使用
type sniffReader struct {
	sc *SniffConn
}

func (r *sniffReader) Read(p []byte) (int, error) {
	// 如果缓存里还有未读的数据，先用缓存
	if r.sc.sniffN < len(r.sc.buf) {
		n := copy(p, r.sc.buf[r.sc.sniffN:])
		r.sc.sniffN += n
		return n, nil
	}

	// 达到嗅探上限
	if len(r.sc.buf) >= SniffByte {
		return 0, io.EOF
	}

	// 读取新数据并追加到缓冲区
	tmp := make([]byte, len(p))
	n, err := r.sc.Conn.Read(tmp)
	if n > 0 {
		r.sc.buf = append(r.sc.buf, tmp[:n]...)
		r.sc.sniffN += n
	}
	copy(p, tmp[:n])
	return n, err
}

// resetSniff 重置嗅探位置，使下一个 matcher 可以从头开始读取
func (c *SniffConn) resetSniff() {
	c.sniffN = 0
}

// newSniffReader 创建一个用于嗅探的 Reader
func (c *SniffConn) newSniffReader() io.Reader {
	c.resetSniff()
	return &sniffReader{sc: c}
}

// SniffedData 返回已嗅探到的数据
func (c *SniffConn) SniffedData() []byte {
	return c.buf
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
