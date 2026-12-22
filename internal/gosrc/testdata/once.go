// want: ok
package main

import "sync"

var (
	once  sync.Once
	calls int
)

func setup() { calls++ }

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			once.Do(setup)
		}()
	}
	wg.Wait()
	if calls != 1 {
		panic("setup ran more than once")
	}
}
