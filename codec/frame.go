// Package codec implements the CoreRPC binary frame protocol.
//
// Frame layout:
//
//	+--------+--------+--------+--------+--------+--------+--------+
//	| Magic  |Version |MsgType | Flags  |      ReqID      | BodyLen|
//	| 2bytes | 1byte  | 1byte  | 1byte  |     4bytes      | 4bytes |
//	+--------+--------+--------+--------+--------+--------+--------+
//	|                        Body (N bytes)                        |
//	+--------------------------------------------------------------+
//
// Total header = 13 bytes.
package codec

import (
	"encoding/binary"
	"errors"
	"io"
)

const (
	// Magic identifies a CoreRPC frame.
	Magic uint16 = 0xC0EC

	frameVersion   = 0x01
	headerSize     = 13 // Magic(2)+Version(1)+MsgType(1)+Flags(1)+ReqID(4)+BodyLen(4)
	maxFrameSize   = 4 * 1024 * 1024 // 4 MB
)

var ErrInvalidMagic = errors.New("codec: invalid magic number")
var ErrFrameTooLarge = errors.New("codec: frame body too large")

// CoreRPCFrameCodec is the default FrameCodec for the CoreRPC protocol.
type CoreRPCFrameCodec struct{}

// ReadFrame reads exactly one frame from r.
func (c *CoreRPCFrameCodec) ReadFrame(r io.Reader) (*Message, error) {
	header := make([]byte, headerSize)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, err
	}

	magic := binary.BigEndian.Uint16(header[0:2])
	if magic != Magic {
		return nil, ErrInvalidMagic
	}

	msgType := header[3]
	flags := header[4]
	reqID := binary.BigEndian.Uint32(header[5:9])
	bodyLen := binary.BigEndian.Uint32(header[9:13])

	if bodyLen > maxFrameSize {
		return nil, ErrFrameTooLarge
	}

	body := make([]byte, bodyLen)
	if bodyLen > 0 {
		if _, err := io.ReadFull(r, body); err != nil {
			return nil, err
		}
	}

	return &Message{
		ReqID:   reqID,
		MsgType: msgType,
		Flags:   flags,
		Payload: body,
	}, nil
}

// WriteFrame encodes data as a frame and writes it to w.
func (c *CoreRPCFrameCodec) WriteFrame(w io.Writer, data []byte, meta FrameMeta) error {
	if uint32(len(data)) > maxFrameSize {
		return ErrFrameTooLarge
	}

	header := make([]byte, headerSize)
	binary.BigEndian.PutUint16(header[0:2], Magic)
	header[2] = frameVersion
	header[3] = meta.MsgType
	header[4] = meta.Flags
	binary.BigEndian.PutUint32(header[5:9], meta.ReqID)
	binary.BigEndian.PutUint32(header[9:13], uint32(len(data)))

	if _, err := w.Write(header); err != nil {
		return err
	}
	if len(data) > 0 {
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	return nil
}

// DefaultFrameCodec is the package-level CoreRPCFrameCodec.
var DefaultFrameCodec FrameCodec = &CoreRPCFrameCodec{}
