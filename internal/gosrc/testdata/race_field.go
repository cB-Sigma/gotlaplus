// want: data race on field a: g1 writes at race_field.go:14 while g2 reads at race_field.go:14
package main

import "sync"

type stats struct{ a, b int }

func main() {
	s := &stats{}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			s.a++
			wg.Done()
		}()
	}
	wg.Wait()
}
