// Package moby4395 models a goroutine leak in Docker's utils.Go helper.
//
//	Upstream: https://github.com/moby/moby/pull/4395
//	Kind:     goroutine leak (a send nobody will ever receive)
//
// utils.Go ran a function in a goroutine and returned a channel that would
// carry its result. The channel was unbuffered, so if the caller gave up on
// the result, for example because another job had already failed, the
// goroutine stayed blocked on its send. The fix gives the channel a buffer
// of one.
package moby4395

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one call to utils.Go whose caller may or may not read the result.
// With fixed true the result channel is buffered.
func Model(fixed bool) func() {
	return func() {
		capacity := 0
		if fixed {
			capacity = 1
		}

		goPromise := func(f func() string) *tla.Chan[string] {
			result := tla.NewChan[string]("result", capacity)
			tla.GoNamed("job", func() {
				result.Send(f())
			})
			return result
		}

		result := goPromise(func() string { return "copy finished" })

		// The caller returns early on some paths and never looks at
		// the channel.
		if callerWaits := tla.Choose(true, false); callerWaits {
			result.Recv()
		}
	}
}
