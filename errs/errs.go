// Package errs 定义了 CoreRPC 框架的错误码管理体系.
// 框架错误码范围: 0-999, 业务错误码范围: 1000+
package errs

import (
	"errors"
	"fmt"
)

// ErrorType 错误类型，区分框架错误和业务错误
type ErrorType int

const (
	FrameworkError ErrorType = 1 // 框架内部错误
	BusinessError  ErrorType = 2 // 业务逻辑错误
)

// 框架错误码定义 (0-999)
const (
	CodeSuccess         = 0
	CodeUnknown         = 1
	CodeTimeout         = 2
	CodeConnectFail     = 3
	CodeEncodeFail      = 4
	CodeDecodeFail      = 5
	CodeServiceNotFound = 6
	CodeMethodNotFound  = 7
	CodeServerPanic     = 8
	CodeServerOverload  = 9
	CodeClientCanceled  = 10
	CodeServerClosed    = 11
)

var (
	ErrSuccess         = &Error{Type: FrameworkError, Code: CodeSuccess, Message: "success"}
	ErrUnknown         = &Error{Type: FrameworkError, Code: CodeUnknown, Message: "unknown error"}
	ErrTimeout         = &Error{Type: FrameworkError, Code: CodeTimeout, Message: "request timeout"}
	ErrConnectFail     = &Error{Type: FrameworkError, Code: CodeConnectFail, Message: "connection failed"}
	ErrEncodeFail      = &Error{Type: FrameworkError, Code: CodeEncodeFail, Message: "encode failed"}
	ErrDecodeFail      = &Error{Type: FrameworkError, Code: CodeDecodeFail, Message: "decode failed"}
	ErrServiceNotFound = &Error{Type: FrameworkError, Code: CodeServiceNotFound, Message: "service not found"}
	ErrMethodNotFound  = &Error{Type: FrameworkError, Code: CodeMethodNotFound, Message: "method not found"}
	ErrServerPanic     = &Error{Type: FrameworkError, Code: CodeServerPanic, Message: "server panic"}
	ErrServerOverload  = &Error{Type: FrameworkError, Code: CodeServerOverload, Message: "server overload"}
	ErrClientCanceled  = &Error{Type: FrameworkError, Code: CodeClientCanceled, Message: "client canceled"}
	ErrServerClosed    = &Error{Type: FrameworkError, Code: CodeServerClosed, Message: "server closed"}
)

// Error 是 CoreRPC 的统一错误类型
type Error struct {
	Type    ErrorType
	Code    int
	Message string
}

// Error 实现 error 接口
func (e *Error) Error() string {
	return fmt.Sprintf("corerpc error: type=%d code=%d msg=%s", e.Type, e.Code, e.Message)
}

// Newf 创建一个格式化消息的业务错误。框架用户使用
func Newf(code int, format string, args ...interface{}) *Error {
	if code < 1000 {
		panic("business error code must be >= 1000")
	}
	return &Error{Type: BusinessError, Code: code, Message: fmt.Sprintf(format, args...)}
}

// Wrap 添加更多的信息
func Wrap(err error, msg string) error {
	if e, ok := err.(*Error); ok {
		return &Error{
			Type:    e.Type,
			Code:    e.Code,
			Message: fmt.Sprintf("%s: %s", e.Message, msg),
		}
	}
	return &Error{Type: FrameworkError, Code: CodeUnknown, Message: msg}
}

// Code 从 error 中提取错误码，如果不是 *Error 类型则返回 CodeUnknown
func Code(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return CodeUnknown
}

// Type 从 error 中提取错误类型
func Type(err error) ErrorType {
	var e *Error
	if errors.As(err, &e) {
		return e.Type
	}
	return FrameworkError
}

// Is 判断 error 是否是指定错误码
func Is(err error, code int) bool {
	return Code(err) == code
}
