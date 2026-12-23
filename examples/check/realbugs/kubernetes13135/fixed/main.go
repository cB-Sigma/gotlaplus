// kubernetes13135 reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/13135
//
// To keep readers out while the cache was being filled, the API server's
// Cacher took its lock in startCaching and left it for the watchCache's
// onReplace hook to release. That hook runs with the watchCache lock held,
// so one path took Cacher then watchCache. Events go the other way:
// watchCache.Add holds its own lock and calls back into Cacher.processEvent,
// which takes the Cacher lock. When the reflector restarted while an event
// was being delivered, each side held the lock the other needed. The fix
// gates readers with a separate usable lock and has startCaching take the
// Cacher lock only briefly, never while calling into the watchCache.
//
// want: ok
package main

import "sync"

type watchCache struct {
	sync.RWMutex
	resourceVersion int
	onReplace       func()
	onEvent         func(event int)
}

// Add stores an event that arrived from etcd.
func (w *watchCache) Add(event int) {
	w.Lock()
	defer w.Unlock()
	w.resourceVersion = event
	w.onEvent(event)
}

// Replace is called by the reflector after every list.
func (w *watchCache) Replace() {
	w.Lock()
	defer w.Unlock()
	w.resourceVersion = 0
	w.onReplace()
}

type Cacher struct {
	sync.RWMutex
	// usable is write-locked while the cache is being filled.
	usable     sync.RWMutex
	watchCache *watchCache
	delivered  int
}

func NewCacher() *Cacher {
	c := &Cacher{watchCache: &watchCache{}}
	c.watchCache.onReplace = func() {
		c.usable.Unlock()
	}
	c.watchCache.onEvent = c.processEvent
	c.usable.Lock()
	return c
}

func (c *Cacher) startCaching() {
	// Terminate all watchers.
	c.Lock()
	c.Unlock()
	// reflector.ListAndWatch; the onReplace hook releases usable.
	c.watchCache.Replace()
	// The watch has ended: keep readers out until the next list.
	c.usable.Lock()
}

func (c *Cacher) processEvent(event int) {
	c.Lock()
	defer c.Unlock()
	c.delivered = event
}

func main() {
	c := NewCacher()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		// The second round is a restart after a watch error.
		for i := 0; i < 2; i++ {
			c.startCaching()
		}
	}()

	// An object changes in etcd and the event reaches the watchCache.
	c.watchCache.Add(1)
	wg.Wait()
}
