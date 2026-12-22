// want: ok
package main

import (
	"sync"
	"sync/atomic"
)

var (
	hits  int64
	ready atomic.Bool
	total atomic.Int32
)

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			atomic.AddInt64(&hits, 1)
			total.Add(2)
			ready.Store(true)
		}()
	}
	wg.Wait()
	if atomic.LoadInt64(&hits) != 2 || total.Load() != 4 || !ready.Load() {
		panic("an atomic update was lost")
	}
	if !atomic.CompareAndSwapInt64(&hits, 2, 5) || atomic.CompareAndSwapInt64(&hits, 2, 6) || hits != 5 {
		panic("compare and swap")
	}
}
