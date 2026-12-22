// Two goroutines add 1 to a counter without a lock. One update can be lost.
package main

import "sync"

var count int

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v := count
			count = v + 1
		}()
	}
	wg.Wait()
	if count != 2 {
		panic("lost update")
	}
}
