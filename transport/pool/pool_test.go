package pool_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/didi/corerpc/transport/pool"
)

func TestWorkerPoolExecutesTasks(t *testing.T) {
	p := pool.NewWorkerPool(4, 64)
	defer p.Stop()

	var count atomic.Int64
	var wg sync.WaitGroup

	const n = 100
	wg.Add(n)
	for i := 0; i < n; i++ {
		p.Submit(func() {
			count.Add(1)
			wg.Done()
		})
	}
	wg.Wait()

	if count.Load() != n {
		t.Errorf("executed %d tasks, want %d", count.Load(), n)
	}
}

func TestWorkerPoolStopDrainsQueue(t *testing.T) {
	p := pool.NewWorkerPool(2, 128)

	var count atomic.Int64
	const n = 50
	for i := 0; i < n; i++ {
		p.Submit(func() { count.Add(1) })
	}
	p.Stop() // blocks until all tasks complete

	if count.Load() != n {
		t.Errorf("after Stop: executed %d tasks, want %d", count.Load(), n)
	}
}

func TestWorkerPoolSingleWorker(t *testing.T) {
	p := pool.NewWorkerPool(1, 32)
	defer p.Stop()

	results := make([]int, 10)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		i := i
		wg.Add(1)
		p.Submit(func() {
			results[i] = i * 2
			wg.Done()
		})
	}
	wg.Wait()
	for i, v := range results {
		if v != i*2 {
			t.Errorf("results[%d] = %d, want %d", i, v, i*2)
		}
	}
}
