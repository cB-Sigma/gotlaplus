// Package kubernetes39479 models a panic when the kubelet's pod killer is
// stopped.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/39479
//	Kind:     send on closed channel
//
// podKiller started one goroutine per pod to kill, and each of them reported
// back on a result channel when it was done so the pod could be taken out of
// the "being killed" set. When the kubelet closed the pod killing channel,
// podKiller returned and its deferred close shut the result channel, while
// kill goroutines could still be running. Their report then hit a closed
// channel and the kubelet panicked. The fix removes the result channel: the
// set is guarded by a mutex and each kill goroutine deletes its own entry.
package kubernetes39479

import "github.com/cB-Sigma/gotlaplus/tla"

// Model asks for one pod to be killed and then shuts the pod killer down.
// With fixed true the killing set is shared under a mutex instead of being
// updated through a channel.
func Model(fixed bool) func() {
	return func() {
		podKillingCh := tla.NewChan[string]("podKillingCh", 1)
		resultCh := tla.NewChan[string]("resultCh", 0)
		lock := tla.NewMutex("killing lock")
		killing := tla.NewVar("killing", map[string]bool{})

		with := func(pod string, present bool) func(map[string]bool) map[string]bool {
			return func(old map[string]bool) map[string]bool {
				set := map[string]bool{}
				for k := range old {
					set[k] = true
				}
				if present {
					set[pod] = true
				} else {
					delete(set, pod)
				}
				return set
			}
		}

		tla.GoNamed("podKiller", func() {
			for {
				pod, open := "", true
				cases := []tla.Case{
					podKillingCh.OnRecv(func(p string, ok bool) { pod, open = p, ok }),
				}
				if !fixed {
					cases = append(cases, resultCh.OnRecv(func(done string, _ bool) {
						killing.Update(with(done, false))
					}))
				}
				tla.Select(cases...)
				if !open {
					if !fixed {
						resultCh.Close() // the deferred close
					}
					return
				}
				if pod == "" {
					continue // a result was handled
				}

				if fixed {
					lock.Lock()
				}
				exists := killing.Load()[pod]
				if !exists {
					killing.Update(with(pod, true))
				}
				if fixed {
					lock.Unlock()
				}
				if exists {
					continue
				}
				tla.GoNamed("kill "+pod, func() {
					tla.Yield("killPod")
					if fixed {
						lock.Lock()
						killing.Update(with(pod, false))
						lock.Unlock()
					} else {
						resultCh.Send(pod)
					}
				})
			}
		})

		// The kubelet finds an unwanted pod, then shuts down.
		podKillingCh.Send("pod-1")
		podKillingCh.Close()
	}
}
