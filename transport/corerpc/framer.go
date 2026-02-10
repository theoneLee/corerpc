package corerpc

import (
	"io"
)

// Framer 负责在 net.Conn 之上进行 Frame 的完整读写.
// TCP 是流式协议，Framer 的核心任务是利用 Header 中的长度信息实现“断句”(解包).
type Framer struct {
	rw io.ReadWriter
}

func NewFramer(rw io.ReadWriter) *Framer {
	return &Framer{rw: rw}
}

// ReadFrame 从连接中读取并解析出一个完整的 Frame.
func (f *Framer) ReadFrame() (*Frame, error) {
	// TODO: 实现逻辑
	// 1. 读取固定长度的 Header (17 字节).
	// 2. 校验 MagicNumber.
	// 3. 根据 MetaLen 和 BodyLen 读取后续数据.
	return nil, nil
}

// WriteFrame 将一个 Frame 完整写入连接.
func (f *Framer) WriteFrame(frame *Frame) error {
	// TODO: 实现逻辑
	// 1. 将 Frame 字段按顺序写入二进制缓冲区.
	// 2. 调用 f.rw.Write 发送整个数据包.
	return nil
}

// 为什么要 Framer？
// 它是解决 TCP 粘包/半包问题的标准解法。通过先读 Header 拿长度，再按需读 Body。
