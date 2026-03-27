package filter_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/didi/corerpc/filter"
	"github.com/didi/corerpc/filter/builtin"
)

// ---- Chain ----

func TestChainEmpty(t *testing.T) {
	final := filter.Handler(func(ctx context.Context, req interface{}) (interface{}, error) {
		return "ok", nil
	})
	chain := filter.Chain(nil, final)
	rsp, err := chain(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if rsp != "ok" {
		t.Errorf("got %v, want \"ok\"", rsp)
	}
}

func TestChainOrder(t *testing.T) {
	var order []string

	makeFilter := func(name string) filter.Filter {
		return filter.FilterFunc(func(ctx context.Context, req interface{}, next filter.Handler) (interface{}, error) {
			order = append(order, name+"-pre")
			rsp, err := next(ctx, req)
			order = append(order, name+"-post")
			return rsp, err
		})
	}

	final := filter.Handler(func(ctx context.Context, req interface{}) (interface{}, error) {
		order = append(order, "handler")
		return "done", nil
	})

	chain := filter.Chain([]filter.Filter{
		makeFilter("A"),
		makeFilter("B"),
	}, final)

	chain(context.Background(), nil)

	want := []string{"A-pre", "B-pre", "handler", "B-post", "A-post"}
	if len(order) != len(want) {
		t.Fatalf("order len: got %d, want %d", len(order), len(want))
	}
	for i := range want {
		if order[i] != want[i] {
			t.Errorf("order[%d]: got %q, want %q", i, order[i], want[i])
		}
	}
}

func TestChainErrorShortCircuit(t *testing.T) {
	expected := errors.New("stop")
	errorFilter := filter.FilterFunc(func(ctx context.Context, req interface{}, next filter.Handler) (interface{}, error) {
		return nil, expected
	})
	var called bool
	final := filter.Handler(func(ctx context.Context, req interface{}) (interface{}, error) {
		called = true
		return nil, nil
	})
	chain := filter.Chain([]filter.Filter{errorFilter}, final)
	_, err := chain(context.Background(), nil)
	if !errors.Is(err, expected) {
		t.Errorf("expected error %v, got %v", expected, err)
	}
	if called {
		t.Error("final handler should not have been called")
	}
}

// ---- Builtin: Recovery ----

func TestRecoveryFilter(t *testing.T) {
	recovery := builtin.Recovery()
	final := filter.Handler(func(ctx context.Context, req interface{}) (interface{}, error) {
		panic("something went wrong")
	})
	chain := filter.Chain([]filter.Filter{recovery}, final)
	_, err := chain(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error from panic recovery, got nil")
	}
	if !errors.Is(err, fmt.Errorf("%w", err)) {
		// just check it's non-nil with the right message
	}
	if err.Error() != "rpcerr(202): panic recovered: something went wrong" {
		t.Errorf("unexpected error message: %v", err)
	}
}

// ---- Builtin: Logging ----

func TestLoggingFilterPassThrough(t *testing.T) {
	logging := builtin.Logging()
	final := filter.Handler(func(ctx context.Context, req interface{}) (interface{}, error) {
		return "logged", nil
	})
	chain := filter.Chain([]filter.Filter{logging}, final)
	rsp, err := chain(context.Background(), "input")
	if err != nil {
		t.Fatal(err)
	}
	if rsp != "logged" {
		t.Errorf("got %v, want \"logged\"", rsp)
	}
}

func TestLoggingFilterPropagatesError(t *testing.T) {
	expected := errors.New("handler error")
	logging := builtin.Logging()
	final := filter.Handler(func(ctx context.Context, req interface{}) (interface{}, error) {
		return nil, expected
	})
	chain := filter.Chain([]filter.Filter{logging}, final)
	_, err := chain(context.Background(), nil)
	if !errors.Is(err, expected) {
		t.Errorf("expected %v, got %v", expected, err)
	}
}
