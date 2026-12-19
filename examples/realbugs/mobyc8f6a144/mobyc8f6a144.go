// Package mobyc8f6a144 models a lost activation in Docker's API server.
//
//	Upstream: https://github.com/moby/moby/commit/8f6a14452dfd88aedc8ac9577a98c38a555baadc
//	Kind:     order violation that ends in a deadlock (a channel is created after its close was skipped)
//
// The API listeners do not accept connections until the activation channel
// is closed by the "acceptconnections" job. That channel was created by the
// "serveapi" job. If acceptconnections ran first it found a nil channel and
// had nothing to close; serveapi then created the channel and its listeners
// waited on it for ever. The fix creates the channel when the package is
// initialised.
package mobyc8f6a144

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs the two jobs side by side.
func Model(fixed bool) func() {
	return func() {
		// With the fix the channel exists from the start.
		created := tla.NewVar("activationLock != nil", fixed)
		activationLock := tla.NewChan[struct{}]("activationLock", 0)

		tla.GoNamed("acceptconnections", func() {
			if created.Load() {
				activationLock.Close()
			}
		})

		tla.GoNamed("serveapi", func() {
			if !fixed {
				created.Store(true)
			}
			// The listener's Accept waits for activation.
			activationLock.Recv()
		})
	}
}
