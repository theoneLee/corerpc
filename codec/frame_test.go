package codec_test

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/didi/corerpc/codec"
)

// ---- WriteFrame / ReadFrame round-trip ----

func TestFrameRoundTrip(t *testing.T) {
	fc := &codec.CoreRPCFrameCodec{}

	tests := []struct {
		name    string
		payload []byte
		meta    codec.FrameMeta
	}{
		{
			name:    "request with body",
			payload: []byte("hello world"),
			meta:    codec.FrameMeta{ReqID: 42, MsgType: codec.MsgTypeRequest, Flags: 0},
		},
		{
			name:    "response empty body",
			payload: []byte{},
			meta:    codec.FrameMeta{ReqID: 1, MsgType: codec.MsgTypeResponse, Flags: 0},
		},
		{
			name:    "error response",
			payload: []byte("internal error"),
			meta:    codec.FrameMeta{ReqID: 7, MsgType: codec.MsgTypeResponse, Flags: 0x01},
		},
		{
			name:    "max reqID",
			payload: []byte{0xDE, 0xAD, 0xBE, 0xEF},
			meta:    codec.FrameMeta{ReqID: 0xFFFFFFFF, MsgType: codec.MsgTypeRequest},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := fc.WriteFrame(&buf, tc.payload, tc.meta); err != nil {
				t.Fatalf("WriteFrame: %v", err)
			}

			msg, err := fc.ReadFrame(&buf)
			if err != nil {
				t.Fatalf("ReadFrame: %v", err)
			}

			if msg.ReqID != tc.meta.ReqID {
				t.Errorf("ReqID: got %d, want %d", msg.ReqID, tc.meta.ReqID)
			}
			if msg.MsgType != tc.meta.MsgType {
				t.Errorf("MsgType: got %d, want %d", msg.MsgType, tc.meta.MsgType)
			}
			if msg.Flags != tc.meta.Flags {
				t.Errorf("Flags: got %d, want %d", msg.Flags, tc.meta.Flags)
			}
			if !bytes.Equal(msg.Payload, tc.payload) {
				t.Errorf("Payload: got %q, want %q", msg.Payload, tc.payload)
			}
		})
	}
}

// ---- Error cases ----

func TestReadFrameInvalidMagic(t *testing.T) {
	fc := &codec.CoreRPCFrameCodec{}
	// Write a frame with wrong magic bytes.
	header := make([]byte, 13)
	header[0] = 0xDE
	header[1] = 0xAD
	_, err := fc.ReadFrame(bytes.NewReader(header))
	if !errors.Is(err, codec.ErrInvalidMagic) {
		t.Fatalf("expected ErrInvalidMagic, got %v", err)
	}
}

func TestReadFrameTooLarge(t *testing.T) {
	fc := &codec.CoreRPCFrameCodec{}
	var buf bytes.Buffer
	// Write a valid header but with bodyLen > 4MB.
	header := make([]byte, 13)
	header[0] = 0xC0
	header[1] = 0xEC
	header[2] = 0x01
	// BodyLen = 5MB
	bodyLen := uint32(5 * 1024 * 1024)
	header[9] = byte(bodyLen >> 24)
	header[10] = byte(bodyLen >> 16)
	header[11] = byte(bodyLen >> 8)
	header[12] = byte(bodyLen)
	buf.Write(header)
	_, err := fc.ReadFrame(&buf)
	if !errors.Is(err, codec.ErrFrameTooLarge) {
		t.Fatalf("expected ErrFrameTooLarge, got %v", err)
	}
}

func TestReadFrameEOF(t *testing.T) {
	fc := &codec.CoreRPCFrameCodec{}
	_, err := fc.ReadFrame(bytes.NewReader(nil))
	if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected EOF or ErrUnexpectedEOF, got %v", err)
	}
}

func TestWriteFrameTooLarge(t *testing.T) {
	fc := &codec.CoreRPCFrameCodec{}
	big := make([]byte, 5*1024*1024)
	err := fc.WriteFrame(io.Discard, big, codec.FrameMeta{})
	if !errors.Is(err, codec.ErrFrameTooLarge) {
		t.Fatalf("expected ErrFrameTooLarge, got %v", err)
	}
}

// ---- DefaultFrameCodec is usable ----

func TestDefaultFrameCodec(t *testing.T) {
	var buf bytes.Buffer
	meta := codec.FrameMeta{ReqID: 1, MsgType: codec.MsgTypeRequest}
	if err := codec.DefaultFrameCodec.WriteFrame(&buf, []byte("ping"), meta); err != nil {
		t.Fatal(err)
	}
	msg, err := codec.DefaultFrameCodec.ReadFrame(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if string(msg.Payload) != "ping" {
		t.Errorf("payload: got %q, want %q", msg.Payload, "ping")
	}
}
