// Package kubernetesc06082b1 models a misuse of sync.WaitGroup in the
// goroutine map used by the volume controllers.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/06082b1bdf4c9ff93e5acf33da49f0b091a47d3e
//	Kind:     data race (WaitGroup.Add from zero concurrent with Wait)
//
// GoRoutineMap counted its running operations in a WaitGroup: Run called
// Add(1) and Wait called wg.Wait. A WaitGroup requires that an Add which
// takes the counter up from zero happens before Wait, and nothing ordered a
// Run on an empty map against a concurrent Wait, so the race detector flagged
// the two. The fix drops the WaitGroup. Wait now takes the map's mutex and
// waits on a condition variable until the map of operations is empty, and a
// finishing operation signals it.
package kubernetesc06082b1

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model calls Run on an empty map from one goroutine and Wait from another.
// With fixed true Wait watches the operations map under the mutex instead of
// using a WaitGroup.
func Model(fixed bool) func() {
	return func() {
		// What Wait looks at and Run changes: the WaitGroup's state when the
		// counter is zero in the old code, the operations map in the new.
		pending := race.New("pending operations")

		mu := tla.NewMutex("goRoutineMap")
		cond := tla.NewCond("goRoutineMap.cond", mu)
		operations := tla.NewVar("len(operations)", 0)
		wg := tla.NewWaitGroup("goRoutineMap.wg")

		operationComplete := func() {
			mu.Lock()
			operations.Update(func(n int) int { return n - 1 })
			mu.Unlock()
			if fixed {
				cond.Signal()
			} else {
				wg.Done()
			}
		}

		tla.GoNamed("Run", func() {
			mu.Lock()
			operations.Update(func(n int) int { return n + 1 })
			pending.Write()
			if !fixed {
				wg.Add(1)
			}
			tla.GoNamed("operation", operationComplete)
			mu.Unlock()
		})

		// Wait
		if fixed {
			mu.Lock()
			for {
				pending.Read()
				if operations.Load() == 0 {
					break
				}
				cond.Wait()
			}
			mu.Unlock()
		} else {
			pending.Read()
			wg.Wait()
		}
	}
}
