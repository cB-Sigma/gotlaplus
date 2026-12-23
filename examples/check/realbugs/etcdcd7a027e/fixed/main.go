// etcdcd7a027e reproduces a data race that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/d7a027e476130efded2005f0b381cd5b283d2978
//
// A watch for an index already in the v2 store's event history is answered
// at once with the stored event. Before sending it, watch stamped the
// store's current index into that event. The event stays in the history, so
// a second watch for the same index stamps the very object the first
// watcher's reader is busy reading. The hub mutex only orders the stamps.
// The fix stamps and sends a clone of the event.
//
// want: ok
package main

import "sync"

type Event struct {
	Action    string
	EtcdIndex uint64
}

func (e *Event) Clone() *Event {
	return &Event{Action: e.Action, EtcdIndex: e.EtcdIndex}
}

type watcherHub struct {
	mutex        sync.Mutex
	EventHistory []*Event
}

func (wh *watcherHub) watch(index int, storeIndex uint64) chan *Event {
	eventChan := make(chan *Event, 1)
	wh.mutex.Lock()
	defer wh.mutex.Unlock()
	e := wh.EventHistory[index]
	ne := e.Clone()
	ne.EtcdIndex = storeIndex
	eventChan <- ne
	return eventChan
}

func main() {
	wh := &watcherHub{EventHistory: []*Event{{Action: "set", EtcdIndex: 1}}}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e := <-wh.watch(0, 2)
			// The event is written to the HTTP response.
			_ = e.EtcdIndex
		}()
	}
	wg.Wait()
}
