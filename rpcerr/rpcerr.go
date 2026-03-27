// Package rpcerr defines typed error codes for CoreRPC.
//
// Code ranges:
//
//	0          - Success
//	1–99       - Codec / framing errors
//	100–199    - Routing errors (service/method not found)
//	200–299    - Framework internal (unmarshal, marshal, panic)
//	300–9999   - Reserved for future framework use
//	10000+     - Business / application use
package rpcerr

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Code is the numeric error code carried on the wire.
type Code uint32

const (
	// Success.
	CodeOK Code = 0

	// Codec / framing (1–99).
	CodeInvalidFrame  Code = 1
	CodeFrameTooLarge Code = 2

	// Routing (100–199).
	CodeMethodNotFound  Code = 100
	CodeServiceNotFound Code = 101

	// Framework internal (200–299).
	CodeUnmarshal Code = 200
	CodeMarshal   Code = 201
	CodePanic     Code = 202
	CodeInternal  Code = 299

	// Business base (10000+).
	CodeBusinessBase Code = 10000
)

// Error is a typed RPC error carrying a code and a message.
type Error struct {
	Code    Code
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("rpcerr(%d): %s", e.Code, e.Message)
}

// New creates a new *Error.
func New(code Code, msg string) *Error {
	return &Error{Code: code, Message: msg}
}

// Newf creates a new *Error with a formatted message.
func Newf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// FromError wraps any error as CodeInternal if it is not already a *Error.
func FromError(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Code: CodeInternal, Message: err.Error()}
}

// IsFramework reports whether err is a framework error (code 1–9999).
func IsFramework(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return false
	}
	return e.Code >= 1 && e.Code <= 9999
}

// IsBusiness reports whether err is a business error (code >= 10000).
func IsBusiness(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return false
	}
	return e.Code >= CodeBusinessBase
}

// Encode serialises e to [uint32 big-endian code][message bytes].
func Encode(e *Error) []byte {
	msg := []byte(e.Message)
	buf := make([]byte, 4+len(msg))
	binary.BigEndian.PutUint32(buf[:4], uint32(e.Code))
	copy(buf[4:], msg)
	return buf
}

// Decode parses bytes produced by Encode back into a *Error.
// If b is shorter than 4 bytes it returns a CodeInternal error.
func Decode(b []byte) *Error {
	if len(b) < 4 {
		return &Error{Code: CodeInternal, Message: "rpcerr: truncated error payload"}
	}
	code := Code(binary.BigEndian.Uint32(b[:4]))
	return &Error{Code: code, Message: string(b[4:])}
}
