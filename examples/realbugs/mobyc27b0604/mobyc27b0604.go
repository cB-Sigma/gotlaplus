// Package mobyc27b0604 models a double close in the event helpers of Docker's
// integration tests.
//
//	Upstream: https://github.com/moby/moby/commit/27b060492c483d61b76f18a529c94a71fdfc5312
//	Kind:     double close (the same matcher runs in two goroutines and closes a channel)
//
// The tests watched the event stream in a goroutine with a matcher that
// closed a per-action channel when the expected event went by. When the test
// timed out, its error path fetched the events again and ran the same matcher
// over them, so the channel could be closed a second time. The fix splits the
// matcher from the processing step: only the observer goroutine closes the
// channel, and the error path only matches.
package mobyc27b0604

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one test waiting for one event.
func Model(fixed bool) func() {
	return func() {
		seen := tla.NewChan[bool]("testActions[start]", 0)

		// match is the matcher; process is what the fix moved out of it.
		match := func() {
			if !fixed {
				seen.Close()
			}
		}
		process := func() {
			if fixed {
				seen.Close()
			}
		}

		tla.GoNamed("observer", func() {
			// The event line arrives on the stream.
			match()
			process()
		})

		if timedOut := tla.Choose(false, true); timedOut {
			// CheckEventError lists the events again and looks for the
			// expected one with the same matcher.
			match()
			return
		}
		seen.Recv()
	}
}
