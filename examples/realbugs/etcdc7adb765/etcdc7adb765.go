// Package etcdc7adb765 models a WaitGroup misuse in an early etcd peer.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/7adb765660aa7548017583bcb338c5398c7c6fca
//	Kind:     order violation (WaitGroup.Add inside the goroutine it accounts for)
//
// A participating peer starts a fixed number of handler goroutines that
// post whatever arrives on its queue, and stop closes the queue and waits
// for them with a WaitGroup. Each handler added itself to the WaitGroup as
// its first statement, so a stop that came before a handler had been
// scheduled did not wait for it. The fix calls Add in participate, before
// each go statement, and defers Done in the handler.
package etcdc7adb765

import "github.com/cB-Sigma/gotlaplus/tla"

const handlers = 2

// Model is participate followed by stop, with nothing sent in between.
func Model(fixed bool) func() {
	return func() {
		wg := tla.NewWaitGroup("peer.wg")
		queue := tla.NewChan[string]("peer.queue", 0)
		exited := tla.NewVar("handlers exited", 0)

		// participate
		for i := 0; i < handlers; i++ {
			if fixed {
				wg.Add(1)
			}
			tla.GoNamed("handle", func() {
				if !fixed {
					wg.Add(1)
				}
				for range queue.All() {
				}
				exited.Update(func(n int) int { return n + 1 })
				wg.Done()
			})
		}

		// stop
		queue.Close()
		wg.Wait()
		n := exited.Load()
		tla.Assert(n == handlers, "stop returned with %d of %d handlers finished", n, handlers)
	}
}
