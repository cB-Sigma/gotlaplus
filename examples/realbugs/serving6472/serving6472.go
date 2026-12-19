// Package serving6472 models an order violation fixed in Knative Serving's
// ingress status prober.
//
//	Upstream: https://github.com/knative/serving/pull/6472
//	Kind:     order violation (counter set after the work that decrements it was queued)
//
// IsReady queued one probe per IP and only afterwards added the number of
// probes to the ingress's pendingCount with a plain +=. A worker could
// finish a probe first and decrement the counter atomically while it was
// still zero, or in the middle of the +=. The counter then never reached
// zero at the moment a worker looked at it, and the ingress was never
// reported ready. The fix sets pendingCount before any work is queued.
package serving6472

import "github.com/cB-Sigma/gotlaplus/tla"

const probes = 2

// Model is one IsReady call and one worker. With fixed true the counter is
// set before the probes are queued, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		pending := tla.NewVar("pendingCount", 0)
		ready := tla.NewVar("ready callbacks", 0)
		queue := tla.NewChan[int]("workQueue", probes)

		var workers tla.WaitGroup
		workers.Go(func() {
			for range queue.All() {
				// The probe succeeded: atomic.AddInt32(&pendingCount, -1).
				left := pending.Update(func(n int) int { return n - 1 })
				if left == 0 {
					ready.Update(func(n int) int { return n + 1 })
				}
			}
		})

		// IsReady.
		if fixed {
			pending.Store(probes)
		}
		for ip := 0; ip < probes; ip++ {
			queue.Send(ip)
		}
		if !fixed {
			// pendingCount += len(workItems): a read and a write.
			n := pending.Load()
			pending.Store(n + probes)
		}

		queue.Close()
		workers.Wait()
		got := ready.Load()
		tla.Assert(got == 1, "all %d probes succeeded but the ingress was reported ready %d times, pendingCount is %d",
			probes, got, pending.Load())
	}
}
