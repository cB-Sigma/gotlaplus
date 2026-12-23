// istio8214 reproduces a data race that was fixed in Istio.
//
// Upstream: https://github.com/istio/istio/pull/8214
//
// The LRU cache bumped its Writes statistic with an atomic add after it had
// released the cache lock, while Stats returned a plain copy of the whole
// statistics struct without any lock. Mixer's Check path does a Set and then
// records the stats, so two concurrent requests had one of them copying the
// struct while the other was adding to it. The fix moves the add inside the
// cache lock and makes Stats take the read lock.
//
// want: ok
package main

import (
	"sync"
	"sync/atomic"
)

type Stats struct {
	Writes int64
}

type lruCache struct {
	sync.RWMutex
	entries map[string]int
	stats   Stats
}

func (c *lruCache) Set(key string, value int) {
	c.Lock()
	c.entries[key] = value
	atomic.AddInt64(&c.stats.Writes, 1)
	c.Unlock()
}

func (c *lruCache) Stats() Stats {
	c.RLock()
	defer c.RUnlock()
	return c.stats
}

func main() {
	c := &lruCache{entries: map[string]int{}}

	// Two concurrent Check requests.
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Set("key", i)
			c.Stats()
		}()
	}
	wg.Wait()
}
