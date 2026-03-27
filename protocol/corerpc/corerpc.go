// Package corerpc implements the CoreRPC binary protocol.
//
// The request payload is encoded as:
//
//	[ServiceLen(2)][Service][MethodLen(2)][Method][Body...]
package corerpc

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/didi/corerpc/codec"
	"github.com/didi/corerpc/protocol"
	"github.com/didi/corerpc/rpcerr"
)

// Protocol implements protocol.Protocol for the CoreRPC binary protocol.
type Protocol struct {
	codec codec.FrameCodec
}

func New() *Protocol {
	return &Protocol{codec: codec.DefaultFrameCodec}
}

func (p *Protocol) DecodeRequest(ctx context.Context, r io.Reader) (*protocol.Request, error) {
	msg, err := p.codec.ReadFrame(r)
	if err != nil {
		return nil, err
	}
	if msg.MsgType != codec.MsgTypeRequest {
		return nil, fmt.Errorf("corerpc: expected request frame, got %d", msg.MsgType)
	}

	svcName, methodName, body, err := decodeEnvelope(msg.Payload)
	if err != nil {
		return nil, err
	}

	return &protocol.Request{
		ReqID:       msg.ReqID,
		ServiceName: svcName,
		MethodName:  methodName,
		Payload:     body,
	}, nil
}

func (p *Protocol) EncodeResponse(ctx context.Context, w io.Writer, rsp *protocol.Response) error {
	payload := rsp.Payload
	var flags uint8
	if rsp.Err != "" {
		flags = 0x01
		e := &rpcerr.Error{Code: rpcerr.Code(rsp.ErrCode), Message: rsp.Err}
		payload = rpcerr.Encode(e)
	}
	return p.codec.WriteFrame(w, payload, codec.FrameMeta{
		ReqID:   rsp.ReqID,
		MsgType: codec.MsgTypeResponse,
		Flags:   flags,
	})
}

// EncodeRequest serializes a request for the client side.
func (p *Protocol) EncodeRequest(reqID uint32, svcName, methodName string, body []byte) ([]byte, error) {
	envelope := encodeEnvelope(svcName, methodName, body)
	// Write into a buffer via WriteFrame.
	var buf writerBuffer
	err := p.codec.WriteFrame(&buf, envelope, codec.FrameMeta{
		ReqID:   reqID,
		MsgType: codec.MsgTypeRequest,
	})
	return buf.data, err
}

// DecodeResponse reads one response frame from r.
func (p *Protocol) DecodeResponse(r io.Reader) (*protocol.Response, error) {
	msg, err := p.codec.ReadFrame(r)
	if err != nil {
		return nil, err
	}
	rsp := &protocol.Response{ReqID: msg.ReqID}
	if msg.Flags&0x01 != 0 {
		e := rpcerr.Decode(msg.Payload)
		rsp.ErrCode = uint32(e.Code)
		rsp.Err = e.Message
	} else {
		rsp.Payload = msg.Payload
	}
	return rsp, nil
}

// encodeEnvelope packs service name, method name, and body into a single byte slice.
func encodeEnvelope(svcName, methodName string, body []byte) []byte {
	svcBytes := []byte(svcName)
	methBytes := []byte(methodName)
	buf := make([]byte, 2+len(svcBytes)+2+len(methBytes)+len(body))
	off := 0
	binary.BigEndian.PutUint16(buf[off:], uint16(len(svcBytes)))
	off += 2
	copy(buf[off:], svcBytes)
	off += len(svcBytes)
	binary.BigEndian.PutUint16(buf[off:], uint16(len(methBytes)))
	off += 2
	copy(buf[off:], methBytes)
	off += len(methBytes)
	copy(buf[off:], body)
	return buf
}

func decodeEnvelope(data []byte) (svcName, methodName string, body []byte, err error) {
	if len(data) < 2 {
		return "", "", nil, fmt.Errorf("corerpc: envelope too short")
	}
	off := 0
	svcLen := int(binary.BigEndian.Uint16(data[off:]))
	off += 2
	if len(data) < off+svcLen {
		return "", "", nil, fmt.Errorf("corerpc: truncated service name")
	}
	svcName = string(data[off : off+svcLen])
	off += svcLen

	if len(data) < off+2 {
		return "", "", nil, fmt.Errorf("corerpc: truncated method length")
	}
	methLen := int(binary.BigEndian.Uint16(data[off:]))
	off += 2
	if len(data) < off+methLen {
		return "", "", nil, fmt.Errorf("corerpc: truncated method name")
	}
	methodName = string(data[off : off+methLen])
	off += methLen

	body = data[off:]
	return
}

// writerBuffer is a simple io.Writer that accumulates bytes.
type writerBuffer struct{ data []byte }

func (b *writerBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	return len(p), nil
}
