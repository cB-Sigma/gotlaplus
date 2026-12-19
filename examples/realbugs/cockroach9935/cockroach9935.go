// Package cockroach9935 models a self-deadlock fixed in CockroachDB's
// logging package.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/9935
//	Kind:     deadlock (a mutex locked twice by the same goroutine)
//
// Writing a log entry takes the logger's mutex. If the log file could not
// be created, the code called exit while still holding that mutex, and exit
// locks it again to flush, so the process hung instead of exiting. The fix
// unlocks the mutex before calling exit.
package cockroach9935

import "github.com/cB-Sigma/gotlaplus/tla"

// Model writes one log entry; creating the log file may fail. With fixed
// true the mutex is released before exit is called.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("logging.mu")

		exit := func() {
			mu.Lock()
			// flush and terminate
			mu.Unlock()
		}

		mu.Lock()
		if createFailed := tla.Choose(false, true); createFailed {
			if fixed {
				mu.Unlock()
			}
			exit()
			return
		}
		mu.Unlock()
	}
}
