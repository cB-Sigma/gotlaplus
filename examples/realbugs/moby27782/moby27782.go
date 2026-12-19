// Package moby27782 models a deadlock between Docker's JSON log follower and
// the fsnotify watcher it uses.
//
//	Upstream: https://github.com/moby/moby/pull/27782
//	Kind:     deadlock (a condition variable wait and a channel send block each other)
//
// A log follower reads file events from an fsnotify watcher. When the log
// watcher was closed, the follower called fileWatcher.Remove from the same
// select that reads the events. Remove waits on a condition variable until
// the watcher's reader goroutine has seen the kernel's IN_IGNORED event. If a
// write event arrived first, the reader goroutine was blocked sending it on
// the unbuffered events channel, and the only goroutine that reads that
// channel was the one stuck in Remove. The fix moves the Remove into its own
// goroutine, which cancels a context when it is done; the follower keeps
// reading events until that context is cancelled.
package moby27782

import "github.com/cB-Sigma/gotlaplus/tla"

type inotifyEvent int

const (
	modified inotifyEvent = iota + 1 // the log file was written to
	ignored                          // the kernel confirms the watch is gone
)

// Model is one follower whose log watcher is closed while the container
// writes one more log line. With fixed true the Remove runs in a separate
// goroutine.
func Model(fixed bool) func() {
	return func() {
		// The kernel's inotify queue, and the fsnotify watcher on top.
		inotify := tla.NewChan[inotifyEvent]("inotify", 2)
		events := tla.NewChan[inotifyEvent]("fileWatcher.Events", 0)
		watcherClosed := tla.NewChan[struct{}]("fileWatcher.done", 0)
		mu := tla.NewMutex("fileWatcher.mu")
		watchRemoved := tla.NewCond("fileWatcher.cv", mu)
		watchExists := tla.NewVar("watchExists", true)

		logWatcherClosed := tla.NewChan[struct{}]("logWatcher.closed", 0)

		// fsnotify's reader goroutine: turn inotify events into Go
		// channel sends until the watcher is closed.
		tla.GoNamed("readEvents", func() {
			defer events.Close()
			for {
				var ev inotifyEvent
				stop := false
				tla.Select(
					watcherClosed.OnRecv(func(struct{}, bool) { stop = true }),
					inotify.OnRecv(func(e inotifyEvent, _ bool) { ev = e }),
				)
				if stop {
					return
				}
				if ev == ignored {
					mu.Lock()
					watchExists.Store(false)
					watchRemoved.Broadcast()
					mu.Unlock()
					continue
				}
				tla.Select(
					events.OnSend(ev, func() {}),
					watcherClosed.OnRecv(func(struct{}, bool) { stop = true }),
				)
				if stop {
					return
				}
			}
		})

		// Remove asks the kernel to drop the watch and waits until the
		// reader goroutine has seen the confirmation.
		remove := func() {
			mu.Lock()
			defer mu.Unlock()
			if !watchExists.Load() {
				return // "can't remove non-existent watch"
			}
			inotify.Send(ignored)
			for watchExists.Load() {
				watchRemoved.Wait()
			}
		}

		tla.GoNamed("container", func() {
			// One more log line is written while all this happens.
			inotify.Send(modified)
		})

		tla.GoNamed("followLogs", func() {
			defer watcherClosed.Close()

			if !fixed {
				for stop := false; !stop; {
					tla.Select(
						events.OnRecv(func(inotifyEvent, bool) {
							// Read the new log lines.
						}),
						logWatcherClosed.OnRecv(func(struct{}, bool) {
							remove()
							stop = true
						}),
					)
				}
				return
			}

			removed := tla.NewChan[struct{}]("ctx.Done", 0)
			followerGone := tla.NewChan[struct{}]("followerGone", 0)
			defer followerGone.Close()
			defer remove()
			tla.GoNamed("remover", func() {
				tla.Select(
					logWatcherClosed.OnRecv(func(struct{}, bool) {
						remove()
						removed.Close()
					}),
					followerGone.OnRecv(func(struct{}, bool) {}),
				)
			})
			for stop := false; !stop; {
				tla.Select(
					events.OnRecv(func(inotifyEvent, bool) {
						// Read the new log lines.
					}),
					removed.OnRecv(func(struct{}, bool) { stop = true }),
				)
			}
		})

		// The container is reset: its log driver closes every reader.
		logWatcherClosed.Close()
	}
}
