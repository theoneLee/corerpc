// Package protocol defines the Protocol interface and shared request/response types.
package protocol

import (
	"context"
	"io"
)

// Request is the protocol-agnostic incoming request.
type Request struct {
	ReqID       uint32
	ServiceName string
	MethodName  string
	Payload     []byte // serialized request body
	UseJSON     bool   // true when the caller used Content-Type: application/json
}

// Response is the protocol-agnostic outgoing response.
type Response struct {
	ReqID   uint32
	Payload []byte // serialized response body
	Err     string // non-empty on error
	ErrCode uint32 // rpcerr.Code; 0 means CodeOK
}

// Protocol decodes requests and encodes responses for a specific protocol.
type Protocol interface {
	DecodeRequest(ctx context.Context, r io.Reader) (*Request, error)
	EncodeResponse(ctx context.Context, w io.Writer, rsp *Response) error
}
