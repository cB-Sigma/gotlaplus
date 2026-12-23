// etcdce129223 reproduces an atomicity violation that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/e129223dbebaa5a13b9564dea27fdcd5bbebb317
//
// Every v3 client watch has a serveStream goroutine that hands buffered
// responses to the subscriber and records the revision of the last one
// delivered. After a reconnect, resumeWatchers read that revision,
// re-created the watch on the server from it and then told serveStream the
// revision it had resumed from. serveStream kept delivering in the meantime,
// so the revision it was told could be behind its own, and it panicked.
// The fix first sends a pause message that makes serveStream drop its buffer
// and stop delivering until the resume is complete.
//
// want: ok
package main

import (
	"sync"
	"sync/atomic"
)

// pause on resumec tells serveStream to stop delivering.
const pause = -1

type watcherStream struct {
	lastRev int64
	outc    chan int64
	resumec chan int64
}

// serveStream forwards the buffered responses, given here by their
// revisions, until the watch has been resumed.
func (ws *watcherStream) serveStream(buffered []int64) {
	for {
		var outc chan int64
		var curRev int64
		if len(buffered) > 0 {
			outc = ws.outc
			curRev = buffered[0]
		}
		select {
		case outc <- curRev:
			atomic.StoreInt64(&ws.lastRev, curRev)
			buffered = buffered[1:]
		case rev := <-ws.resumec:
			buffered = nil
			if rev == pause {
				continue
			}
			if rev != atomic.LoadInt64(&ws.lastRev) {
				panic("unexpected resume revision")
			}
			return
		}
	}
}

func resumeWatchers(ws *watcherStream) {
	ws.resumec <- pause
	rev := atomic.LoadInt64(&ws.lastRev)
	// The watch is re-created on the server, starting after rev.
	ws.resumec <- rev
}

func main() {
	ws := &watcherStream{
		lastRev: 1,
		outc:    make(chan int64),
		resumec: make(chan int64),
	}
	donec := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		// The subscriber.
		select {
		case <-ws.outc:
		case <-donec:
		}
	}()
	go func() {
		defer wg.Done()
		ws.serveStream([]int64{2})
	}()
	resumeWatchers(ws)
	close(donec)
	wg.Wait()
}
