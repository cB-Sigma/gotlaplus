// Package moby33293 models a self-inflicted blocked send in Docker's client.
//
//	Upstream: https://github.com/moby/moby/pull/33293
//	Kind:     deadlock (a send on an unbuffered channel before anyone can receive)
//
// ContainerWait returns a result channel and an error channel to its caller.
// When the HTTP request failed up front, it sent the error on the error
// channel before returning it. The channel was unbuffered and the caller did
// not have it yet, so the send could never complete. The fix gives the error
// channel a buffer of one.
package moby33293

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one call to ContainerWait followed by the caller reading the
// outcome. With fixed true the error channel is buffered.
func Model(fixed bool) func() {
	return func() {
		capacity := 0
		if fixed {
			capacity = 1
		}

		containerWait := func() (*tla.Chan[int], *tla.Chan[string]) {
			results := tla.NewChan[int]("results", 0)
			errs := tla.NewChan[string]("errs", capacity)

			// The request to the daemon either fails or goes through.
			if requestFailed := tla.Choose(false, true); requestFailed {
				errs.Send("request failed")
				return results, errs
			}
			tla.GoNamed("response", func() {
				results.Send(0)
			})
			return results, errs
		}

		results, errs := containerWait()
		tla.Select(
			results.OnRecv(func(int, bool) {}),
			errs.OnRecv(func(string, bool) {}),
		)
	}
}
