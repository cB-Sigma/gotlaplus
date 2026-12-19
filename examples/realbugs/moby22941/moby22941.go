// Package moby22941 models a data race fixed in a Docker daemon test.
//
//	Upstream: https://github.com/moby/moby/pull/22941
//	Kind:     data race (goroutine closure captures the loop variable)
//
// The test looped over request/response pairs and, for each, started a
// goroutine that wrote pair[0] to one end of a pipe. The closure referred to
// the loop variable itself, which before Go 1.22 was one variable shared by
// all iterations, and the loop was not guaranteed to wait for the goroutine
// before moving on. The next iteration could then assign pair while the
// goroutine was reading it. The fix passes pair[0] to the goroutine as an
// argument, so it is evaluated by the loop before the goroutine starts.
package moby22941

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is the loop over two test cases. With fixed true the request is
// passed to the goroutine as an argument.
func Model(fixed bool) func() {
	return func() {
		pair := race.New("loop variable pair")
		pipe := tla.NewMutex("pipe write lock")

		write := func() {
			pipe.Lock()
			pipe.Unlock()
		}

		for range 2 {
			// The range statement assigns the next test case.
			pair.Write()
			if fixed {
				pair.Read()
				tla.GoNamed("writer", write)
			} else {
				tla.GoNamed("writer", func() {
					pair.Read()
					write()
				})
			}
		}
	}
}
