// Package moby27037 models a data race fixed in a Docker integration test.
//
//	Upstream: https://github.com/moby/moby/pull/27037
//	Kind:     data race (goroutine closure captures the loop variable)
//
// The stats test started one goroutine per API version in a
// for i := 17; i <= 21; i++ loop, and each goroutine built its version
// string from i. Before Go 1.22 that was a single variable, so the loop's
// i++ raced with the goroutines reading it, and a goroutine could ask for a
// version other than its own. The fix passes i to the goroutine as an
// argument.
package moby27037

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is the loop cut down to two API versions. With fixed true each
// goroutine gets its own copy of the counter.
func Model(fixed bool) func() {
	return func() {
		counter := race.New("loop variable i")
		var requests tla.WaitGroup

		// i := 17
		counter.Write()
		for range 2 {
			requests.Add(1)
			if fixed {
				// The argument is evaluated here, in the loop.
				counter.Read()
				tla.Go(func() {
					defer requests.Done()
				})
			} else {
				tla.Go(func() {
					defer requests.Done()
					// fmt.Sprintf("v1.%d", i)
					counter.Read()
				})
			}
			// i++
			counter.Read()
			counter.Write()
		}
		requests.Wait()
	}
}
