// Package kubernetes81091 models a data race fixed in a Kubernetes scheduler
// test.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/81091
//	Kind:     data race (unsynchronised counter increment)
//
// The scheduler runs its filter plugins for many nodes in parallel. A fake
// filter plugin used in tests counted its calls with a plain
// numFilterCalled++, so workers checking different nodes read and wrote the
// counter at the same time. The fix makes the counter an int32 updated with
// atomic.AddInt32.
package kubernetes81091

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

const nodes = 2

// Model is findNodesThatFit checking two nodes with two workers. With fixed
// true the plugin counts its calls atomically.
func Model(fixed bool) func() {
	return func() {
		var filter func()
		var check func()

		if fixed {
			numFilterCalled := tla.NewVar("numFilterCalled", 0)
			filter = func() {
				numFilterCalled.Update(func(n int) int { return n + 1 })
			}
			check = func() {
				n := numFilterCalled.Load()
				tla.Assert(n == nodes, "numFilterCalled is %d after %d calls", n, nodes)
			}
		} else {
			numFilterCalled := race.New("numFilterCalled")
			filter = func() {
				// numFilterCalled++
				numFilterCalled.Read()
				numFilterCalled.Write()
			}
			check = func() {}
		}

		toProcess := tla.NewChan[int]("nodes to check", nodes)
		for i := range nodes {
			toProcess.Send(i)
		}
		toProcess.Close()

		wg := tla.NewWaitGroup("workers")
		for range nodes {
			wg.Go(func() {
				for range toProcess.All() {
					filter()
				}
			})
		}
		wg.Wait()
		check()
	}
}
