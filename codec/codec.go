package codec

import (
	"io"

	"google.golang.org/protobuf/proto"
)

// Serializer handles protobuf serialization.
type Serializer interface {
	Marshal(v proto.Message) ([]byte, error)
	Unmarshal(data []byte, v proto.Message) error
}

// FrameMeta carries per-frame metadata used when writing a frame.
type FrameMeta struct {
	ReqID   uint32
	MsgType uint8
	Flags   uint8
}

// FrameCodec reads/writes length-delimited frames.
type FrameCodec interface {
	ReadFrame(r io.Reader) (*Message, error)
	WriteFrame(w io.Writer, data []byte, meta FrameMeta) error
}

// Message is the in-memory representation of a decoded frame.
type Message struct {
	ReqID   uint32
	MsgType uint8
	Flags   uint8
	Payload []byte
}

// MsgType constants.
const (
	MsgTypeRequest  uint8 = 0x01
	MsgTypeResponse uint8 = 0x02
)
