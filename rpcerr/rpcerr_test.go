package rpcerr_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/didi/corerpc/rpcerr"
)

func TestEncodeDecode(t *testing.T) {
	tests := []struct {
		code rpcerr.Code
		msg  string
	}{
		{rpcerr.CodeOK, ""},
		{rpcerr.CodeMethodNotFound, "method \"Foo\" not found"},
		{rpcerr.CodePanic, "panic recovered: index out of range"},
		{rpcerr.CodeBusinessBase, "user not found"},
		{rpcerr.CodeInternal, ""},
	}
	for _, tc := range tests {
		e := rpcerr.New(tc.code, tc.msg)
		got := rpcerr.Decode(rpcerr.Encode(e))
		if got.Code != tc.code {
			t.Errorf("code: want %d got %d", tc.code, got.Code)
		}
		if got.Message != tc.msg {
			t.Errorf("message: want %q got %q", tc.msg, got.Message)
		}
	}
}

func TestDecodeTruncated(t *testing.T) {
	got := rpcerr.Decode([]byte{0x00, 0x01})
	if got.Code != rpcerr.CodeInternal {
		t.Errorf("want CodeInternal, got %d", got.Code)
	}
}

func TestFromError(t *testing.T) {
	plain := fmt.Errorf("something went wrong")
	e := rpcerr.FromError(plain)
	if e.Code != rpcerr.CodeInternal {
		t.Errorf("want CodeInternal, got %d", e.Code)
	}
	if e.Message != plain.Error() {
		t.Errorf("message mismatch")
	}

	typed := rpcerr.New(rpcerr.CodeMethodNotFound, "not found")
	wrapped := fmt.Errorf("outer: %w", typed)
	got := rpcerr.FromError(wrapped)
	if got.Code != rpcerr.CodeMethodNotFound {
		t.Errorf("want CodeMethodNotFound, got %d", got.Code)
	}
}

func TestIsFramework(t *testing.T) {
	if !rpcerr.IsFramework(rpcerr.New(rpcerr.CodeMethodNotFound, "")) {
		t.Error("CodeMethodNotFound should be framework")
	}
	if !rpcerr.IsFramework(rpcerr.New(rpcerr.CodePanic, "")) {
		t.Error("CodePanic should be framework")
	}
	if rpcerr.IsFramework(rpcerr.New(rpcerr.CodeBusinessBase, "")) {
		t.Error("CodeBusinessBase should NOT be framework")
	}
	if rpcerr.IsFramework(errors.New("plain")) {
		t.Error("plain error should NOT be framework")
	}
}

func TestIsBusiness(t *testing.T) {
	if rpcerr.IsBusiness(rpcerr.New(rpcerr.CodePanic, "")) {
		t.Error("CodePanic should NOT be business")
	}
	if !rpcerr.IsBusiness(rpcerr.New(rpcerr.CodeBusinessBase, "")) {
		t.Error("CodeBusinessBase should be business")
	}
	if !rpcerr.IsBusiness(rpcerr.New(rpcerr.CodeBusinessBase+500, "")) {
		t.Error("CodeBusinessBase+500 should be business")
	}
}

func TestErrorString(t *testing.T) {
	e := rpcerr.New(rpcerr.CodeMethodNotFound, "no such method")
	want := "rpcerr(100): no such method"
	if e.Error() != want {
		t.Errorf("want %q, got %q", want, e.Error())
	}
}
