// Package mobyc03ea216 models a self-deadlock in Docker's "ps" exited filter.
//
//	Upstream: https://github.com/moby/moby/commit/03ea2166b66632ee7cdd824d7acd87b15c9bccb2
//	Kind:     deadlock (a mutex locked twice by the same goroutine)
//
// To list a container, the daemon locks the container's state and then
// applies the filters. The exited filter compared the wanted codes with
// container.GetExitCode(), and that accessor locks the same state mutex.
// Go mutexes are not reentrant, so "docker ps --filter exited=N" hung on the
// first stopped container. The fix reads the ExitCode field directly, since
// the lock is already held.
package mobyc03ea216

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one "ps --filter exited=1" request racing with the monitor that
// records a container's exit. With fixed true the filter reads the exit code
// without taking the lock again.
func Model(fixed bool) func() {
	return func() {
		state := tla.NewMutex("container.State")
		running := tla.NewVar("Running", true)
		exitCode := tla.NewVar("ExitCode", 0)

		getExitCode := func() int {
			state.Lock()
			code := exitCode.Load()
			state.Unlock()
			return code
		}

		tla.GoNamed("monitor", func() {
			// The container's process ends with status 1.
			state.Lock()
			exitCode.Store(1)
			running.Store(false)
			state.Unlock()
		})

		// The ps handler, for the one container there is.
		const wanted = 1
		listed := false
		state.Lock()
		if !running.Load() {
			var code int
			if fixed {
				code = exitCode.Load()
			} else {
				code = getExitCode()
			}
			listed = code == wanted
		}
		state.Unlock()
		_ = listed
	}
}
