package pool

import "sync"

type task struct {
	f func()
}

// WorkerPool is a fixed-size goroutine pool.
type WorkerPool struct {
	ch   chan task
	wg   sync.WaitGroup
}

func NewWorkerPool(workers int, queueSize int) *WorkerPool {
	p := &WorkerPool{
		ch: make(chan task, queueSize),
	}
	for i := 0; i < workers; i++ {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			for t := range p.ch {
				t.f()
			}
		}()
	}
	return p
}

// Submit enqueues a function for execution.
func (p *WorkerPool) Submit(f func()) {
	p.ch <- task{f: f}
}

// Stop closes the queue and waits for all workers to finish.
func (p *WorkerPool) Stop() {
	close(p.ch)
	p.wg.Wait()
}
