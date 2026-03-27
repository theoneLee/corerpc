// Package builtin provides built-in filters: logging and recovery.
package builtin

import (
	"context"
	"log"
	"time"

	"github.com/didi/corerpc/filter"
	"github.com/didi/corerpc/rpcerr"
)

// Logging returns a filter that logs each request/response.
func Logging() filter.Filter {
	return filter.FilterFunc(func(ctx context.Context, req interface{}, next filter.Handler) (interface{}, error) {
		start := time.Now()
		rsp, err := next(ctx, req)
		log.Printf("[corerpc] req=%T elapsed=%s err=%v", req, time.Since(start), err)
		return rsp, err
	})
}

// Recovery returns a filter that recovers from panics.
func Recovery() filter.Filter {
	return filter.FilterFunc(func(ctx context.Context, req interface{}, next filter.Handler) (rsp interface{}, err error) {
		defer func() {
			if r := recover(); r != nil {
				err = rpcerr.Newf(rpcerr.CodePanic, "panic recovered: %v", r)
			}
		}()
		return next(ctx, req)
	})
}
