// Two goroutines add 1 to a counter, holding a mutex while they do.
package main

import "sync"

var (
	mu    sync.Mutex
	count int
)

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu.Lock()
			v := count
			count = v + 1
			mu.Unlock()
		}()
	}
	wg.Wait()
	if count != 2 {
		panic("lost update")
	}
}
