// Package serving3068 models a send on a closed channel fixed in Knative
// Serving.
//
//	Upstream: https://github.com/knative/serving/pull/3068
//	Kind:     send on closed channel
//
// The worker pool's Wait closed the work channel to tell the workers to
// stop. A caller that submitted more work with Go after Wait had been called
// then sent on the closed channel and panicked. The fix adds a separate done
// channel: Wait closes that one, Go checks it and drops the work if it is
// closed, and the work channel is closed only once the outstanding work has
// drained.
//
// The check in Go and the send that follows it are two steps, so the patch
// only covers a Go that starts after Wait. Overlapping shows the window that
// is left when the two run at the same time.
package serving3068

import "github.com/cB-Sigma/gotlaplus/tla"

// pool is the worker pool with a single worker.
type pool struct {
	fixed       bool
	work        *tla.Chan[int]
	done        *tla.Chan[struct{}]
	drained     *tla.Chan[struct{}]
	outstanding *tla.WaitGroup
}

func newPool(fixed bool) *pool {
	p := &pool{
		fixed:       fixed,
		work:        tla.NewChan[int]("workCh", 2),
		done:        tla.NewChan[struct{}]("doneCh", 0),
		drained:     tla.NewChan[struct{}]("drained", 0),
		outstanding: tla.NewWaitGroup("outstanding"),
	}
	tla.GoNamed("worker", func() {
		for range p.work.All() {
			p.outstanding.Done()
		}
	})
	return p
}

// submit is the pool's Go method.
func (p *pool) submit(job int) {
	if p.fixed {
		accepting := true
		tla.Select(
			p.done.OnRecv(func(struct{}, bool) { accepting = false }),
			tla.Default(func() {}),
		)
		if !accepting {
			return
		}
	}
	p.outstanding.Add(1)
	p.work.Send(job)
}

// wait is the pool's Wait method: stop taking work and block until what was
// queued has run.
func (p *pool) wait() {
	if p.fixed {
		p.done.Close()
	} else {
		p.work.Close()
	}
	tla.GoNamed("drainer", func() {
		p.outstanding.Wait()
		if p.fixed {
			p.work.Close()
		}
		p.drained.Close()
	})
	p.drained.Recv()
}

// Model is a caller that submits a job, waits for the pool, and then
// submits one more. With fixed true the pool has the done channel from the
// upstream patch.
func Model(fixed bool) func() {
	return func() {
		p := newPool(fixed)
		p.submit(1)
		p.wait()
		p.submit(2)
	}
}

// Overlapping is the patched pool with a client that submits from its own
// goroutine while Wait runs, as the test added by the patch does.
func Overlapping() func() {
	return func() {
		p := newPool(true)
		tla.GoNamed("client", func() {
			p.submit(1)
			p.submit(2)
		})
		p.wait()
	}
}
