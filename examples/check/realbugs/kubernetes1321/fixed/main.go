// kubernetes1321 reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/1321
//
// The watch Mux delivered each event to every watcher's unbuffered result
// channel while holding the Mux lock. A watcher that had stopped reading and
// called Stop needed that same lock to remove itself and close its channel,
// so the distributor waited for a receive that would never come and Stop
// waited for the lock. The fix gives each watcher a stopped channel that Stop
// closes before taking the lock, and the distributor selects on it alongside
// the send.
//
// want: ok
package main

import "sync"

type Mux struct {
	lock        sync.Mutex
	watchers    map[int64]*muxWatcher
	nextWatcher int64
}

type muxWatcher struct {
	result  chan string
	stopped chan struct{}
	stop    sync.Once
	id      int64
	m       *Mux
}

// Watch adds a new watcher to the Mux.
func (m *Mux) Watch() *muxWatcher {
	m.lock.Lock()
	defer m.lock.Unlock()
	id := m.nextWatcher
	m.nextWatcher++
	w := &muxWatcher{
		result:  make(chan string),
		stopped: make(chan struct{}),
		id:      id,
		m:       m,
	}
	m.watchers[id] = w
	return w
}

// stopWatching stops the given watcher and removes it from the list.
func (m *Mux) stopWatching(id int64) {
	m.lock.Lock()
	defer m.lock.Unlock()
	w, ok := m.watchers[id]
	if !ok {
		// No need to do anything, it's already been removed from the list.
		return
	}
	delete(m.watchers, id)
	close(w.result)
}

// distribute sends the event to all watchers. Blocking.
func (m *Mux) distribute(event string) {
	m.lock.Lock()
	defer m.lock.Unlock()
	for _, w := range m.watchers {
		select {
		case w.result <- event:
		case <-w.stopped:
		}
	}
}

// Stop stops watching and removes mw from its list.
func (mw *muxWatcher) Stop() {
	mw.stop.Do(func() {
		close(mw.stopped)
		mw.m.stopWatching(mw.id)
	})
}

func main() {
	m := &Mux{watchers: map[int64]*muxWatcher{}}
	w := m.Watch()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		m.distribute("added")
	}()

	// The watcher's owner has lost interest: it calls Stop instead of
	// receiving from the result channel.
	w.Stop()
	wg.Wait()
}
