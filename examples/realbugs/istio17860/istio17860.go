// Package istio17860 models a stall in the Istio pilot agent's Envoy restart
// logic.
//
//	Upstream: https://github.com/istio/istio/pull/17860
//	Kind:     deadlock (a lock is held across a wait that only the blocked goroutine can end)
//
// Restart took the agent's mutex and, still holding it, waited for the
// current Envoy epoch to go live before starting the next one. If that Envoy
// exited instead, the agent's run loop received the exit status but needed
// the same mutex to remove the epoch, so it could not make progress, and
// Restart kept waiting for a process that was gone. In the real agent a 20
// second timer eventually ended the wait; the model leaves the timer out, so
// the stall shows up as a deadlock. The fix releases the mutex before
// waiting, uses a separate mutex to serialise restarts, and stops waiting
// when the epoch is no longer active.
package istio17860

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is an agent with Envoy epoch 0 running and a second Restart coming
// in. Epoch 0 either goes live or exits. With fixed true the state mutex is
// not held during the wait and the wait ends when epoch 0 is removed.
func Model(fixed bool) func() {
	return func() {
		mutex := tla.NewMutex("agent.mutex")
		restartMutex := tla.NewMutex("agent.restartMutex")
		activeEpochs := tla.NewVar("activeEpochs", []int{})
		status := tla.NewChan[int]("statusCh", 0)
		cancelled := tla.NewChan[struct{}]("ctx.Done", 0)

		// What the liveness probe and isActive poll for.
		epoch0Live := tla.NewChan[struct{}]("epoch0Live", 0)
		epoch0Removed := tla.NewChan[struct{}]("epoch0Removed", 0)
		epoch1Started := tla.NewVar("epoch1Started", false)

		waitUntilLive := func() {
			if fixed {
				tla.Select(
					epoch0Live.OnRecv(func(struct{}, bool) {}),
					epoch0Removed.OnRecv(func(struct{}, bool) {}),
				)
				return
			}
			epoch0Live.Recv()
		}

		restart := func(epoch int, runEnvoy func()) {
			if fixed {
				restartMutex.Lock()
				defer restartMutex.Unlock()
			}
			mutex.Lock()
			hasActiveEpoch := len(activeEpochs.Load()) > 0
			activeEpochs.Update(func(e []int) []int { return append(e, epoch) })
			if fixed {
				mutex.Unlock()
			} else {
				defer mutex.Unlock()
			}
			if hasActiveEpoch {
				waitUntilLive()
			}
			runEnvoy()
		}

		// The agent's run loop: handle Envoy exits until none are left.
		tla.GoNamed("agent.Run", func() {
			for {
				stop := false
				tla.Select(
					status.OnRecv(func(epoch int, _ bool) {
						mutex.Lock()
						activeEpochs.Update(func(e []int) []int {
							var rest []int
							for _, x := range e {
								if x != epoch {
									rest = append(rest, x)
								}
							}
							return rest
						})
						if epoch == 0 {
							epoch0Removed.Close()
						}
						stop = len(activeEpochs.Load()) == 0
						mutex.Unlock()
					}),
					cancelled.OnRecv(func(struct{}, bool) { stop = true }),
				)
				if stop {
					return
				}
			}
		})

		// The first config arrives and Envoy epoch 0 is started. It
		// will either become live or exit with an error.
		restart(0, func() {
			tla.GoNamed("envoy0", func() {
				if becomesLive := tla.Choose(true, false); becomesLive {
					epoch0Live.Close()
					return
				}
				status.Send(0)
			})
		})

		// A second config arrives. Epoch 1 keeps running for the rest
		// of the model.
		restart(1, func() { epoch1Started.Store(true) })

		cancelled.Close()
	}
}
