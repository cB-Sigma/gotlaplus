// kubernetes77796 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/77796
//
// Cacher.dispatchEvent truncates the watchersBuffer slice under the cacher
// lock and then walks it without the lock, because it is only ever meant to
// run on one goroutine at a time. An apiserver test called it from a new
// goroutine in every iteration of a loop and did not wait for that goroutine
// before the next iteration, so two calls could overlap.
// The fix adds a WaitGroup and waits at the end of each iteration.
//
// want: ok
package main

import "sync"

type Cacher struct {
	sync.RWMutex
	watchers       []string
	watchersBuffer []string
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

func (c *Cacher) dispatchEvent() {
	c.startDispatching()
	// The buffer is then read without the lock.
	for range c.watchersBuffer {
	}
}

func main() {
	cacher := &Cacher{watchers: []string{"watcher"}}

	for i := 0; i < 2; i++ {
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			cacher.dispatchEvent()
		}()
		wg.Wait()
	}
}
