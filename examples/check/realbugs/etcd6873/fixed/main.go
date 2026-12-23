// etcd6873 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/6873
//
// The gRPC proxy's watchBroadcasts runs a goroutine that coalesces
// broadcasts whenever an update is signalled, taking the watchBroadcasts
// mutex to do so. stop took that mutex, closed the update channel and then
// waited for the goroutine to finish, still holding the mutex. If the
// goroutine had already picked up an update it was waiting for the mutex,
// and neither side could move.
// The fix releases the mutex before waiting.
//
// want: ok
package main

import "sync"

type watchBroadcasts struct {
	mu      sync.Mutex
	bcasts  int
	updatec chan struct{}
	donec   chan struct{}
}

func newWatchBroadcasts() *watchBroadcasts {
	wbs := &watchBroadcasts{
		bcasts:  2,
		updatec: make(chan struct{}, 1),
		donec:   make(chan struct{}),
	}
	go func() {
		defer close(wbs.donec)
		for range wbs.updatec {
			wbs.coalesce()
		}
	}()
	return wbs
}

func (wbs *watchBroadcasts) coalesce() {
	wbs.mu.Lock()
	if wbs.bcasts > 1 {
		wbs.bcasts = 1
	}
	wbs.mu.Unlock()
}

// update signals the loop unless a signal is already pending.
func (wbs *watchBroadcasts) update() {
	select {
	case wbs.updatec <- struct{}{}:
	default:
	}
}

func (wbs *watchBroadcasts) stop() {
	wbs.mu.Lock()
	wbs.bcasts = 0
	close(wbs.updatec)
	wbs.mu.Unlock()
	<-wbs.donec
}

func main() {
	wbs := newWatchBroadcasts()
	wbs.update()
	wbs.stop()
}
