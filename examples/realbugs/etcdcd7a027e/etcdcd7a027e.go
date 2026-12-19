// Package etcdcd7a027e models a data race on events handed out by etcd's
// v2 store watcher hub.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/d7a027e476130efded2005f0b381cd5b283d2978
//	Kind:     data race (a shared event modified after it has been given away)
//
// A watch for an index that is already in the hub's event history is
// answered at once with the stored event. Before sending it, watch stamped
// the store's current index into that event. The event object stays in the
// history, so a second watch for the same index stamps the very object the
// first watcher's reader is busy reading. The hub mutex only orders the two
// stamps, not the readers. The fix stamps and sends a clone of the event.
package etcdcd7a027e

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is two watchers that ask for the same event from the history and
// each read what they were given.
func Model(fixed bool) func() {
	return func() {
		hubMu := tla.NewMutex("watcherHub.mutex")
		stored := race.New("event in history")

		watcher := func(name string) {
			clone := race.New(name + "'s clone")
			tla.GoNamed(name, func() {
				mine := stored
				hubMu.Lock()
				if fixed {
					stored.Read() // event.Clone()
					mine = clone
				}
				mine.Write() // EtcdIndex = storeIndex
				hubMu.Unlock()

				// The watcher takes the event off its channel and
				// writes it to the HTTP response.
				mine.Read()
			})
		}
		watcher("watcher 1")
		watcher("watcher 2")
	}
}
