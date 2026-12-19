// Package kubernetes5316 models a goroutine leak fixed in Kubernetes.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/5316
//	Kind:     goroutine leak (a send nobody will ever receive)
//
// The API server ran each request in a goroutine and waited for its result
// with a timeout. The result channels were unbuffered, so when the timeout
// won, the worker stayed blocked on its send for ever. The fix gives each
// channel a buffer of one.
package kubernetes5316

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one call to finishRequest. With fixed true the result channels
// are buffered, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		capacity := 0
		if fixed {
			capacity = 1
		}
		done := tla.NewChan[bool]("done", capacity)
		errs := tla.NewChan[string]("errs", capacity)

		tla.GoNamed("worker", func() {
			// The request either fails or succeeds; both are possible.
			if tla.Choose(true, false) {
				errs.Send("request failed")
			} else {
				done.Send(true)
			}
		})

		// Wait for the worker or for the timeout, whichever comes first.
		// The timeout can fire at any moment, so it is a free choice.
		if timedOut := tla.Choose(false, true); timedOut {
			return
		}
		tla.Select(
			done.OnRecv(func(bool, bool) {}),
			errs.OnRecv(func(string, bool) {}),
		)
	}
}
