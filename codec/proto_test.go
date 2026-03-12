package codec_test

import (
	"testing"

	"github.com/didi/corerpc/codec"
	hello "github.com/didi/corerpc/example/proto"
)

func TestProtoSerializerRoundTrip(t *testing.T) {
	s := &codec.ProtoSerializer{}
	msg := &hello.HelloRequest{Name: "CoreRPC"}

	data, err := s.Marshal(msg)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	out := &hello.HelloRequest{}
	if err := s.Unmarshal(data, out); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if out.GetName() != msg.GetName() {
		t.Errorf("Name: got %q, want %q", out.GetName(), msg.GetName())
	}
}

func TestDefaultSerializerEmptyMessage(t *testing.T) {
	msg := &hello.HelloRequest{}
	data, err := codec.DefaultSerializer.Marshal(msg)
	if err != nil {
		t.Fatalf("Marshal empty: %v", err)
	}
	out := &hello.HelloRequest{}
	if err := codec.DefaultSerializer.Unmarshal(data, out); err != nil {
		t.Fatalf("Unmarshal empty: %v", err)
	}
}
