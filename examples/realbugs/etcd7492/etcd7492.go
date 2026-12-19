// Package etcd7492 models a deadlock between etcd's simple-token store and
// its TTL keeper.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/7492
//	Kind:     deadlock (a channel send under a mutex the receiver needs)
//
// Assigning a token took the token store's mutex and, still holding it,
// sent the token to the TTL keeper over a channel with room for one. The
// keeper's loop, on a tick, deleted expired tokens through a callback that
// takes the same mutex. Once the keeper was waiting for the mutex it could
// no longer drain the channel, so an assignment that found the channel full
// blocked with the mutex held. The fix drops the channel: the keeper's token
// map gets its own mutex, always taken before the store's.
package etcd7492

import "github.com/cB-Sigma/gotlaplus/tla"

// Model authenticates three times while the keeper's ticker fires once.
func Model(fixed bool) func() {
	return func() {
		simpleTokensMu := tla.NewMutex("simpleTokensMu")
		tokensMu := tla.NewMutex("keeper.tokensMu") // exists only in the fix
		tracked := tla.NewVar("keeper.tokens", 0)
		addTokenCh := tla.NewChan[struct{}]("addSimpleTokenCh", 1)
		stopCh := tla.NewChan[struct{}]("stopCh", 0)
		stopped := tla.NewChan[struct{}]("stopped", 0)

		// The ticker fires once, at any moment after start.
		ticker := tla.NewChan[struct{}]("ticker", 1)
		ticker.Send(struct{}{})

		// deleteToken is the callback the keeper uses to drop an
		// expired token from the store.
		deleteToken := func() {
			simpleTokensMu.Lock()
			simpleTokensMu.Unlock()
		}

		tla.GoNamed("keeper", func() {
			for running := true; running; {
				cases := []tla.Case{
					ticker.OnRecv(func(struct{}, bool) {
						if fixed {
							tokensMu.Lock()
						}
						for range tracked.Load() {
							deleteToken()
						}
						tracked.Store(0)
						if fixed {
							tokensMu.Unlock()
						}
					}),
					stopCh.OnRecv(func(struct{}, bool) {
						stopped.Send(struct{}{})
						running = false
					}),
				}
				if !fixed {
					cases = append(cases, addTokenCh.OnRecv(func(struct{}, bool) {
						tracked.Update(func(n int) int { return n + 1 })
					}))
				}
				tla.Select(cases...)
			}
		})

		assignToken := func() {
			if fixed {
				tokensMu.Lock()
				simpleTokensMu.Lock()
				tracked.Update(func(n int) int { return n + 1 })
				simpleTokensMu.Unlock()
				tokensMu.Unlock()
				return
			}
			simpleTokensMu.Lock()
			addTokenCh.Send(struct{}{})
			simpleTokensMu.Unlock()
		}

		for range 3 {
			assignToken()
		}

		// Disable auth: stop the keeper and wait for it.
		stopCh.Send(struct{}{})
		stopped.Recv()
	}
}
