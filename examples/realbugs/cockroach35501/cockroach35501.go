// Package cockroach35501 models a loop variable race fixed in CockroachDB.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/35501
//	Kind:     data race (goroutines share the range loop's variable)
//
// validateChecks started one goroutine per check constraint from inside a
// "for _, c := range checks" loop, and each goroutine used c.Name. In the Go
// of the time all iterations shared one variable c, so the loop overwrote it
// for the next check while the goroutines of earlier iterations were reading
// it, and a goroutine could validate the wrong constraint. The fix copies
// the element into a variable declared inside the loop body.
package cockroach35501

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

const checks = 2

// Model validates two check constraints. With fixed true every iteration has
// its own copy of the constraint.
func Model(fixed bool) func() {
	return func() {
		// The memory behind c in each iteration: the same variable every
		// time before the fix, a fresh one per iteration after it.
		var c [checks]*race.Memory
		shared := race.New("loop variable c")
		for i := range c {
			c[i] = shared
			if fixed {
				c[i] = race.New("c := checks[i]")
			}
		}

		var grp tla.WaitGroup
		for i := 0; i < checks; i++ {
			c[i].Write() // the loop assigns the next check
			grp.Go(func() {
				c[i].Read() // validateCheckInTxn(..., &c.Name)
			})
		}
		grp.Wait()
	}
}
