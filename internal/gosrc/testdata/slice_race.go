// want: data race: g1 writes at slice_race.go:14 while g2 writes at slice_race.go:14
package main

import "sync"

// Two goroutines write the same element through two slices of one array.
func main() {
	data := []int{0, 0}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		view := data[:1]
		go func() {
			view[0] = i
			wg.Done()
		}()
	}
	wg.Wait()
}
