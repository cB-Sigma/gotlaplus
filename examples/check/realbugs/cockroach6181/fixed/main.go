// cockroach6181 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/6181
//
// LookupRangeDescriptor logged the range descriptor cache while holding its
// read lock, and formatting the cache calls String, which takes the read
// lock again. Another lookup that had finished reading and was waiting for
// the write lock could get in between, and then the nested read lock waited
// for the writer while the writer waited for the outer read lock.
// The fix logs with stringLocked, which assumes the lock is already held.
//
// want: ok
package main

import (
	"fmt"
	"sync"
)

type rangeDescriptorCache struct {
	rangeCacheMu sync.RWMutex
	rangeCache   map[int]string
}

func (rdc *rangeDescriptorCache) String() string {
	rdc.rangeCacheMu.RLock()
	defer rdc.rangeCacheMu.RUnlock()
	return rdc.stringLocked()
}

func (rdc *rangeDescriptorCache) stringLocked() string {
	return fmt.Sprintf("%d cached descriptors", len(rdc.rangeCache))
}

func (rdc *rangeDescriptorCache) LookupRangeDescriptor(key int) string {
	rdc.rangeCacheMu.RLock()
	_ = fmt.Sprintf("lookup range descriptor: key=%d\n%s", key, rdc.stringLocked())
	desc, ok := rdc.rangeCache[key]
	rdc.rangeCacheMu.RUnlock()
	if ok {
		return desc
	}

	// Cache miss: look the descriptor up and take the write lock to add it.
	desc = "descriptor"
	rdc.rangeCacheMu.Lock()
	rdc.rangeCache[key] = desc
	rdc.rangeCacheMu.Unlock()
	return desc
}

func main() {
	rdc := &rangeDescriptorCache{rangeCache: map[int]string{}}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rdc.LookupRangeDescriptor(i)
		}()
	}
	wg.Wait()
}
