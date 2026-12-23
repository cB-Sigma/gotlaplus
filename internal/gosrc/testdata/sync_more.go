// want: ok
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type cache struct {
	sync.RWMutex
	cond  *sync.Cond
	fresh bool
}

func (c *cache) String() string { return "cache" }

type level int

func (l level) String() string {
	if l == 0 {
		return "low"
	}
	return "high"
}

func main() {
	// A condition variable on the read side of an RWMutex.
	c := &cache{}
	c.cond = sync.NewCond(c.RLocker())
	done := make(chan bool)
	go func() {
		c.RLock()
		for !c.fresh {
			c.cond.Wait()
		}
		c.RUnlock()
		done <- true
	}()
	c.Lock()
	c.fresh = true
	c.Unlock()
	c.cond.Broadcast()
	<-done

	// Locks written as literals, and a Cond's own lock.
	mu := &sync.Mutex{}
	wg := sync.WaitGroup{}
	ready := sync.NewCond(&sync.Mutex{})
	state := 0
	wg.Add(1)
	go func() {
		defer wg.Done()
		ready.L.Lock()
		state = 1
		ready.L.Unlock()
		ready.Signal()
	}()
	ready.L.Lock()
	for state == 0 {
		ready.Wait()
	}
	ready.L.Unlock()
	wg.Wait()
	mu.Lock()
	mu.Unlock()

	// A sync method used as a function value.
	var group sync.WaitGroup
	group.Add(1)
	finish := group.Done
	go finish()
	group.Wait()

	// fmt calls String for us.
	if fmt.Sprintf("%s %v %s", c, level(1), level(0)) != "cache high low" {
		panic("Stringer")
	}
	var n atomic.Uint32
	var raw uint64
	n.Add(2)
	atomic.AddUint64(&raw, 3)
	var p atomic.Pointer[cache]
	p.Store(c)
	if n.Load() != 2 || atomic.LoadUint64(&raw) != 3 || p.Load() != c {
		panic("atomics")
	}
	names := append([]string(nil), "a")
	if len(names) != 1 {
		panic("conversion of nil")
	}
}
