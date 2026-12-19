// Package kubernetes38669 models a goroutine leak in the API server's watch
// cache.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/38669
//	Kind:     goroutine leak (a send nobody will ever receive)
//
// A cacheWatcher's process goroutine first replays the initial events to the
// result channel and only then starts reading its input. If the client went
// away and the watcher was stopped while the replay was still blocked on the
// result channel, nothing could wake it: Stop only closed the input channel.
// The fix adds a done channel that Stop closes, and every send to the result
// channel selects on it.
package kubernetes38669

import "github.com/cB-Sigma/gotlaplus/tla"

// Model creates a watcher with two initial events and unbuffered channels,
// then stops it without reading any result, as the upstream regression test
// does. With fixed true the sends give up once the watcher is stopped.
func Model(fixed bool) func() {
	return func() {
		const initEvents = 2

		lock := tla.NewMutex("watcher.lock")
		stopped := tla.NewVar("stopped", false)
		input := tla.NewChan[int]("input", 0)
		result := tla.NewChan[int]("result", 0)
		done := tla.NewChan[struct{}]("done", 0)

		stop := func() {
			lock.Lock()
			defer lock.Unlock()
			if !stopped.Load() {
				stopped.Store(true)
				if fixed {
					done.Close()
				}
				input.Close()
			}
		}

		sendWatchCacheEvent := func(event int) {
			if fixed {
				tla.Select(
					result.OnSend(event, func() {}),
					done.OnRecv(func(struct{}, bool) {}),
				)
				return
			}
			result.Send(event)
		}

		tla.GoNamed("process", func() {
			for event := 0; event < initEvents; event++ {
				sendWatchCacheEvent(event)
			}
			defer result.Close()
			defer stop()
			for event := range input.All() {
				sendWatchCacheEvent(event)
			}
		})

		stop()
	}
}
