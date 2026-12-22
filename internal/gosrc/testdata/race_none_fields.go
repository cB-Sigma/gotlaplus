// want: ok
package main

import "sync"

type stats struct{ a, b int }

var xs = []int{0, 0}

// Different fields and different elements are different memory.
func main() {
	s := &stats{}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		s.a++
		xs[0] = len(xs)
		wg.Done()
	}()
	go func() {
		s.b++
		xs[1] = len(xs)
		wg.Done()
	}()
	wg.Wait()
	if s.a != 1 || s.b != 1 || xs[0] != 2 || xs[1] != 2 {
		panic("lost")
	}
}
