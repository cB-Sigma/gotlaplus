// serving3068 reproduces a send on a closed channel that was fixed in Knative Serving.
//
// Upstream: https://github.com/knative/serving/pull/3068
//
// The worker pool's Wait closed the work channel to tell the workers to
// stop. A caller that submitted more work with Go after Wait had been called
// then sent on the closed channel and panicked.
//
// want: panic: send on closed channel
package main

import (
	"errors"
	"sync"
)

type impl struct {
	wg     sync.WaitGroup
	workCh chan func() error
	result error
}

// New starts a pool with a single worker.
func New() *impl {
	p := &impl{workCh: make(chan func() error, 2)}
	go func() {
		for work := range p.workCh {
			if err := work(); err != nil {
				p.result = err
			}
			p.wg.Done()
		}
	}()
	return p
}

func (p *impl) Go(w func() error) {
	p.wg.Add(1)
	p.workCh <- w
}

// Wait stops the workers and blocks until what was queued has run.
func (p *impl) Wait() error {
	close(p.workCh)
	p.wg.Wait()
	return p.result
}

func main() {
	p := New()
	p.Go(func() error { return nil })
	p.Wait()
	p.Go(func() error { return errors.New("too late") })
}
