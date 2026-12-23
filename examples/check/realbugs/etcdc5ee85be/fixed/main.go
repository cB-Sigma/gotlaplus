// etcdc5ee85be reproduces a data race that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/5ee85bea7ca62fe4bf4ab5866ff9862abb42a6bc
//
// Each server watch stream runs a receive loop and a send loop and keeps a
// map of the watch ids that may need a progress notification. The receive
// loop deleted an id when the client cancelled a watch, and the send loop
// looked ids up and cleared their flag whenever it sent events, with nothing
// guarding the map. The fix adds a mutex and takes it around both accesses.
//
// want: ok
package main

import "sync"

type serverWatchStream struct {
	mu       sync.Mutex
	progress map[int64]bool
}

func (sws *serverWatchStream) recvLoop(id int64) {
	// The client cancels the watch.
	sws.mu.Lock()
	delete(sws.progress, id)
	sws.mu.Unlock()
}

func (sws *serverWatchStream) sendLoop(id int64) {
	// Events were sent for the watch, so it needs no progress notification.
	sws.mu.Lock()
	if _, ok := sws.progress[id]; ok {
		sws.progress[id] = false
	}
	sws.mu.Unlock()
}

func main() {
	sws := &serverWatchStream{progress: map[int64]bool{1: true}}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		sws.recvLoop(1)
	}()
	go func() {
		defer wg.Done()
		sws.sendLoop(1)
	}()
	wg.Wait()
}
