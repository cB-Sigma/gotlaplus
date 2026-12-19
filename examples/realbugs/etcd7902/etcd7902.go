// Package etcd7902 models a deadlock in etcd's election stress runner.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/7902
//	Kind:     deadlock (a lock held while waiting for a peer that needs it)
//
// The runner drove every client through rounds of acquire, validate and
// release, wrapping validate and release in one shared mutex. In the
// election test a follower's release waits for the leader to announce the
// next round by closing a channel, and the leader does that in its own
// release. A follower that got the mutex first waited for the leader while
// the leader waited for the mutex. The fix removes the shared mutex from the
// round loop and leaves locking to the runners that need it.
package etcd7902

import "github.com/cB-Sigma/gotlaplus/tla"

// Model plays one round with a leader and a follower.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("doRounds.mu")
		nextRound := tla.NewChan[struct{}]("nextc", 0)
		wg := tla.NewWaitGroup("clients")

		// critical runs f the way doRounds ran validate and release.
		critical := func(f func()) {
			if fixed {
				f()
				return
			}
			mu.Lock()
			f()
			mu.Unlock()
		}
		round := func(release func()) {
			critical(func() {}) // validate
			critical(release)
		}

		wg.Add(2)
		tla.GoNamed("leader", func() {
			defer wg.Done()
			round(func() { nextRound.Close() })
		})
		tla.GoNamed("follower", func() {
			defer wg.Done()
			round(func() { nextRound.Recv() })
		})
		wg.Wait()
	}
}
