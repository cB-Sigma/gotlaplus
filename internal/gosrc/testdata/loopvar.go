// want: ok
package main

import "sync"

var seen [3]bool

// Each iteration has its own i, as Go 1.22 specifies.
func main() {
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			seen[i] = true
		}()
	}
	wg.Wait()
	if !seen[0] || !seen[1] || !seen[2] {
		panic("an iteration was skipped")
	}
}
