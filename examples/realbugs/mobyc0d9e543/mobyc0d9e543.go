// Package mobyc0d9e543 models a self-deadlock in an early Docker's
// Container.Stop.
//
//	Upstream: https://github.com/moby/moby/commit/0d9e54367f7bf7da9670de723d533eaa920868c8
//	Kind:     deadlock (a mutex locked twice by the same goroutine)
//
// Stop takes the container's state lock, sends SIGTERM and gives the process
// ten seconds to exit. If it does not, Stop falls back to killing it. The
// fallback called the exported Kill, which takes the state lock itself, so a
// container that ignored SIGTERM made Stop hang for ever with the lock held.
// The fix calls the unexported kill, which expects the lock to be held.
package mobyc0d9e543

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one Stop of a container whose process may or may not react to
// SIGTERM. With fixed true the fallback uses kill instead of Kill.
func Model(fixed bool) func() {
	return func() {
		state := tla.NewMutex("container.State")
		sigkill := tla.NewChan[struct{}]("SIGKILL", 1)
		exited := tla.NewChan[struct{}]("exited", 0)

		tla.GoNamed("process", func() {
			if honoursTerm := tla.Choose(true, false); !honoursTerm {
				sigkill.Recv()
			}
			exited.Close()
		})

		kill := func() {
			sigkill.Send(struct{}{})
			exited.Recv() // wait for the process to be gone
		}
		Kill := func() {
			state.Lock()
			kill()
			state.Unlock()
		}

		// Stop. SIGTERM has been sent; wait for the exit or the timeout.
		state.Lock()
		timedOut := false
		tla.Select(
			exited.OnRecv(func(struct{}, bool) {}),
			tla.Default(func() { timedOut = true }),
		)
		if timedOut {
			if fixed {
				kill()
			} else {
				Kill()
			}
		}
		state.Unlock()
	}
}
