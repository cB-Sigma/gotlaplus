// kubernetes38669 reproduces a goroutine leak that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/38669
//
// A cacheWatcher's process goroutine in the API server's watch cache first
// replays the initial events to the result channel and only then starts
// reading its input. If the client went away and the watcher was stopped
// while the replay was still blocked on the result channel, nothing could
// wake it: stop only closed the input channel. The fix adds a done channel
// that stop closes, and every send to the result channel selects on it.
//
// want: ok
package main

import "sync"

type cacheWatcher struct {
	sync.Mutex
	input   chan int
	result  chan int
	done    chan struct{}
	stopped bool
}

func newCacheWatcher(initEvents []int) *cacheWatcher {
	watcher := &cacheWatcher{
		input:  make(chan int),
		result: make(chan int),
		done:   make(chan struct{}),
	}
	go watcher.process(initEvents)
	return watcher
}

func (c *cacheWatcher) stop() {
	c.Lock()
	defer c.Unlock()
	if !c.stopped {
		c.stopped = true
		close(c.done)
		close(c.input)
	}
}

func (c *cacheWatcher) sendWatchCacheEvent(event int) {
	select {
	case c.result <- event:
	case <-c.done:
	}
}

func (c *cacheWatcher) process(initEvents []int) {
	for _, event := range initEvents {
		c.sendWatchCacheEvent(event)
	}
	defer close(c.result)
	defer c.stop()
	for event := range c.input {
		c.sendWatchCacheEvent(event)
	}
}

func main() {
	// The client goes away without reading any result.
	w := newCacheWatcher([]int{1, 2})
	w.stop()
}
