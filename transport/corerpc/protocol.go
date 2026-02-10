package corerpc

const (
	MagicNumber = 0xCF52 // 'CR'
	Version     = 1
)

const (
	TypeRequest   = 1
	TypeResponse  = 2
	TypeHeartbeat = 3
)

const (
	CodecProtobuf = 1
	CodecJSON     = 2
)

// Frame 代表一套二进制协议帧.
type Frame struct {
	Magic    uint16
	Version  uint8
	Type     uint8
	CodecID  uint8
	Seq      uint32 // Request ID
	MetaLen  uint32
	BodyLen  uint32
	MetaData []byte // 原始元数据字节流
	Payload  []byte // 原始业务数据字节流
}

// TODO: 提供从二进制流解析 Frame 以及将 Frame 序列化为二进制流的方法.
// 提示：使用 encoding/binary.BigEndian 处理字节序.
