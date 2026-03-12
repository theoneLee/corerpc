package corerpc_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/didi/corerpc/protocol"
	"github.com/didi/corerpc/protocol/corerpc"
)

func TestEncodeDecodeRequest(t *testing.T) {
	p := corerpc.New()
	body := []byte{0x01, 0x02, 0x03}

	frame, err := p.EncodeRequest(99, "HelloService", "SayHello", body)
	if err != nil {
		t.Fatalf("EncodeRequest: %v", err)
	}

	req, err := p.DecodeRequest(context.Background(), bytes.NewReader(frame))
	if err != nil {
		t.Fatalf("DecodeRequest: %v", err)
	}

	if req.ReqID != 99 {
		t.Errorf("ReqID: got %d, want 99", req.ReqID)
	}
	if req.ServiceName != "HelloService" {
		t.Errorf("ServiceName: got %q, want %q", req.ServiceName, "HelloService")
	}
	if req.MethodName != "SayHello" {
		t.Errorf("MethodName: got %q, want %q", req.MethodName, "SayHello")
	}
	if !bytes.Equal(req.Payload, body) {
		t.Errorf("Payload: got %v, want %v", req.Payload, body)
	}
}

func TestEncodeDecodeResponse(t *testing.T) {
	p := corerpc.New()

	t.Run("success response", func(t *testing.T) {
		var buf bytes.Buffer
		rsp := &protocol.Response{ReqID: 5, Payload: []byte("result")}
		if err := p.EncodeResponse(context.Background(), &buf, rsp); err != nil {
			t.Fatalf("EncodeResponse: %v", err)
		}
		got, err := p.DecodeResponse(&buf)
		if err != nil {
			t.Fatalf("DecodeResponse: %v", err)
		}
		if got.ReqID != 5 {
			t.Errorf("ReqID: got %d, want 5", got.ReqID)
		}
		if !bytes.Equal(got.Payload, []byte("result")) {
			t.Errorf("Payload: got %q, want %q", got.Payload, "result")
		}
		if got.Err != "" {
			t.Errorf("unexpected Err: %q", got.Err)
		}
	})

	t.Run("error response", func(t *testing.T) {
		var buf bytes.Buffer
		rsp := &protocol.Response{ReqID: 6, Err: "something failed"}
		if err := p.EncodeResponse(context.Background(), &buf, rsp); err != nil {
			t.Fatalf("EncodeResponse: %v", err)
		}
		got, err := p.DecodeResponse(&buf)
		if err != nil {
			t.Fatalf("DecodeResponse: %v", err)
		}
		if got.Err != "something failed" {
			t.Errorf("Err: got %q, want %q", got.Err, "something failed")
		}
	})
}

func TestDecodeRequestEmptyServiceName(t *testing.T) {
	p := corerpc.New()
	// Empty service name should still work.
	frame, err := p.EncodeRequest(1, "", "Method", nil)
	if err != nil {
		t.Fatalf("EncodeRequest: %v", err)
	}
	req, err := p.DecodeRequest(context.Background(), bytes.NewReader(frame))
	if err != nil {
		t.Fatalf("DecodeRequest: %v", err)
	}
	if req.ServiceName != "" {
		t.Errorf("ServiceName: got %q, want empty", req.ServiceName)
	}
	if req.MethodName != "Method" {
		t.Errorf("MethodName: got %q, want %q", req.MethodName, "Method")
	}
}
