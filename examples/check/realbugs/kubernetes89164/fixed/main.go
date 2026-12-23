// kubernetes89164 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/89164
//
// The apiserver Cacher has one goroutine that dispatches events to watchers.
// Its dispatchEvent method resets the watchersBuffer slice under the cacher
// lock and then walks it without the lock, which is safe only because nobody
// else calls it. A test called dispatchEvent directly from its own goroutine,
// and that call could overlap one made by the cacher's goroutine, for
// instance when its bookmark timer fired.
// The fix makes the test call processEvent, which queues the event for the
// dispatch goroutine instead.
//
// want: ok
package main

import (
	"sync"
	"time"
)

type Cacher struct {
	sync.RWMutex
	watchers       []string
	watchersBuffer []string
	incoming       chan string
	stopCh         chan struct{}
}

// startDispatching resets the buffer under the lock.
func (c *Cacher) startDispatching() {
	c.Lock()
	defer c.Unlock()
	c.watchersBuffer = c.watchersBuffer[:0]
	for _, watcher := range c.watchers {
		c.watchersBuffer = append(c.watchersBuffer, watcher)
	}
}

func (c *Cacher) dispatchEvent(event string) {
	c.startDispatching()
	// The buffer is then walked without the lock.
	for range c.watchersBuffer {
	}
}

func (c *Cacher) processEvent(event string) {
	c.incoming <- event
}

// dispatchEvents is the cacher's own goroutine.
func (c *Cacher) dispatchEvents() {
	bookmarkTimer := time.NewTimer(time.Second)
	defer bookmarkTimer.Stop()
	for {
		select {
		case event := <-c.incoming:
			c.dispatchEvent(event)
		case <-bookmarkTimer.C:
			c.dispatchEvent("bookmark")
		case <-c.stopCh:
			return
		}
	}
}

func main() {
	cacher := &Cacher{
		watchers: []string{"watcher"},
		incoming: make(chan string, 1),
		stopCh:   make(chan struct{}),
	}

	var dispatcher sync.WaitGroup
	dispatcher.Add(1)
	go func() {
		defer dispatcher.Done()
		cacher.dispatchEvents()
	}()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		cacher.processEvent("bookmark")
	}()
	wg.Wait()

	close(cacher.stopCh)
	dispatcher.Wait()
}
