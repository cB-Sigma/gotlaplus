// istio8144 reproduces a data race that was fixed in Istio.
//
// Upstream: https://github.com/istio/istio/pull/8144
//
// The TTL cache runs an evicter goroutine that calls a user callback for
// every expired entry. The test's callback counted its calls in a plain int
// with callbacks++, and the test goroutine read that int to check the count
// while the evicter could still be running.
//
// want: data race
package main

import (
	"sync"
	"time"
)

type ttlCache struct {
	mu          sync.Mutex
	entries     map[string]int
	callback    func(key string, value int)
	stopEvicter chan bool
}

// evicter drops expired entries on every tick until the cache is stopped.
func (c *ttlCache) evicter() {
	for {
		select {
		case <-c.stopEvicter:
			return
		case <-time.After(time.Second):
			c.evictExpired()
		}
	}
}

func (c *ttlCache) evictExpired() {
	c.mu.Lock()
	value, expired := c.entries["k1"]
	delete(c.entries, "k1")
	c.mu.Unlock()
	if expired {
		c.callback("k1", value)
	}
}

func (c *ttlCache) Set(key string, value int) {
	c.mu.Lock()
	c.entries[key] = value
	c.mu.Unlock()
}

type callbackRecorder struct {
	callbacks int
}

func (c *callbackRecorder) callback(key string, value int) {
	c.callbacks++
}

func main() {
	c := &callbackRecorder{}
	ttl := &ttlCache{
		entries:     map[string]int{},
		callback:    c.callback,
		stopEvicter: make(chan bool),
	}
	go ttl.evicter()

	// The test adds an entry, lets it expire and checks the count.
	ttl.Set("k1", 1)
	if c.callbacks != 1 {
		// t.Errorf("Got %d callbacks, expected 1", ...)
	}
	close(ttl.stopEvicter)
}
