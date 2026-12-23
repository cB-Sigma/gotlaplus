// etcdc91ff6f3 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/91ff6f30b50a14158ec10cdd24836d775a336f52
//
// A watchBroadcast in the gRPC proxy guards its set of receivers with a
// read-write mutex, and its size and empty helpers take the read lock.
// delete removed a watcher with the write lock held and then called empty to
// decide whether to adjust a metric, so it waited for a lock it was holding
// itself. The fix looks at the length of the receiver set directly while the
// lock is held.
//
// want: ok
package main

import "sync"

type watcher struct {
	id int64
}

type watchBroadcast struct {
	mu        sync.RWMutex
	receivers map[*watcher]struct{}
}

var watchersCoalescing = 1

func (wb *watchBroadcast) size() int {
	wb.mu.RLock()
	defer wb.mu.RUnlock()
	return len(wb.receivers)
}

func (wb *watchBroadcast) empty() bool { return wb.size() == 0 }

func (wb *watchBroadcast) delete(w *watcher) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	delete(wb.receivers, w)
	if len(wb.receivers) > 0 {
		// The remaining watchers no longer share the stream with w.
		watchersCoalescing--
	}
}

func main() {
	w1, w2 := &watcher{id: 1}, &watcher{id: 2}
	wb := &watchBroadcast{receivers: map[*watcher]struct{}{w1: {}, w2: {}}}
	wb.delete(w1)
}
