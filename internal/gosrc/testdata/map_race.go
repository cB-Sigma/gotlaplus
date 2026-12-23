// want: data race on a map: g1 writes at map_race.go:14 while g2 writes at map_race.go:14
package main

import "sync"

// Two goroutines write different keys of one map with no lock. Go's maps are
// not safe for that.
func main() {
	seen := map[int]bool{}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			seen[i] = true
			wg.Done()
		}()
	}
	wg.Wait()
}
