// Package etcdc2e59635 models a WaitGroup misuse in an early etcd peer
// sender.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/2e59635bea6a105581087bb93f68186f35cb0263
//	Kind:     order violation (WaitGroup.Add inside the goroutine it accounts for)
//
// An idle peer posted each message from a fresh goroutine and counted those
// goroutines in a WaitGroup so that stop could wait for them. The Add was
// the first statement of the new goroutine instead of coming before the go
// statement. A stop that ran before the goroutine was scheduled saw a zero
// counter and returned while the post was still to come. The fix moves the
// Add in front of the go statement.
package etcdc2e59635

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one send followed by stop.
func Model(fixed bool) func() {
	return func() {
		wg := tla.NewWaitGroup("peer.wg")
		posted := tla.NewVar("posts finished", 0)

		// send
		if fixed {
			wg.Add(1)
		}
		tla.GoNamed("post", func() {
			if !fixed {
				wg.Add(1)
			}
			posted.Update(func(n int) int { return n + 1 })
			wg.Done()
		})

		// stop
		wg.Wait()
		n := posted.Load()
		tla.Assert(n == 1, "stop returned with %d of 1 posts finished", n)
	}
}
