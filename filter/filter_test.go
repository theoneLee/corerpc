package filter

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestChain(t *testing.T) {
	// 记录执行顺序
	var result []string

	// 创建过滤器 A
	filterA := func(next HandleFunc) HandleFunc {
		return func(ctx context.Context, req interface{}) (interface{}, error) {
			result = append(result, "A_input")
			rsp, err := next(ctx, req)
			result = append(result, "A_output")
			return rsp, err
		}
	}

	// 创建过滤器 B
	filterB := func(next HandleFunc) HandleFunc {
		return func(ctx context.Context, req interface{}) (interface{}, error) {
			result = append(result, "B_input")
			rsp, err := next(ctx, req)
			result = append(result, "B_output")
			return rsp, err
		}
	}

	// 最终的处理函数
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		result = append(result, "handler")
		return "rsp_data", nil
	}

	// 测试场景 1: 多个过滤器
	t.Run("multiple filters", func(t *testing.T) {
		result = []string{}
		chained := Chain([]Filter{filterA, filterB}, handler)

		rsp, err := chained(context.Background(), "req_data")

		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if rsp != "rsp_data" {
			t.Errorf("expected rsp_data, got %v", rsp)
		}

		// 验证“洋葱模型”顺序：A_in -> B_in -> handler -> B_out -> A_out
		expected := []string{"A_input", "B_input", "handler", "B_output", "A_output"}
		if !reflect.DeepEqual(result, expected) {
			t.Errorf("execution order mismatch.\nexpected: %v\ngot:      %v", expected, result)
		}
	})

	// 测试场景 2: 空过滤器列表
	t.Run("empty filters", func(t *testing.T) {
		result = []string{}
		chained := Chain(nil, handler)

		rsp, err := chained(context.Background(), "req_data")

		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if rsp != "rsp_data" {
			t.Errorf("expected rsp_data, got %v", rsp)
		}

		expected := []string{"handler"}
		if !reflect.DeepEqual(result, expected) {
			t.Errorf("execution order mismatch.\nexpected: %v\ngot:      %v", expected, result)
		}
	})

	// 测试场景 3: 异常流转
	t.Run("error handling", func(t *testing.T) {
		errHandler := func(ctx context.Context, req interface{}) (interface{}, error) {
			return nil, errors.New("biz error")
		}

		chained := Chain([]Filter{filterA}, errHandler)
		_, err := chained(context.Background(), "req_data")

		if err == nil || err.Error() != "biz error" {
			t.Errorf("expected biz error, got %v", err)
		}
	})
}
