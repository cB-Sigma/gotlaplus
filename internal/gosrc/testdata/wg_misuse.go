// want: data race on a WaitGroup
package main

import "sync"

// Add is called from inside the goroutine, so Wait can run first and
// return before the work has started.
func main() {
	var wg sync.WaitGroup
	go func() {
		wg.Add(1)
		defer wg.Done()
	}()
	wg.Wait()
}
