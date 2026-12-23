// want: invariant: NeverBoth is false
package main

import (
	"sync"
	"sync/atomic"
)

var (
	started atomic.Bool
	count   int32
)

// NeverBoth reads two atomics, which a rule may do.
func NeverBoth() bool { return !(started.Load() && atomic.LoadInt32(&count) == 2) }

func main() {
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			started.Store(true)
			atomic.AddInt32(&count, 1)
		}()
	}
	wg.Wait()
}
