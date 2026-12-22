// Three philosophers, three forks. Everyone picks up the lower-numbered
// fork first, so they cannot wait on each other in a circle.
package main

import "sync"

var forks [3]sync.Mutex

func philosopher(i int, wg *sync.WaitGroup) {
	defer wg.Done()
	first, second := i, (i+1)%3
	if second < first {
		first, second = second, first
	}
	forks[first].Lock()
	forks[second].Lock()
	// eat
	forks[second].Unlock()
	forks[first].Unlock()
}

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go philosopher(i, &wg)
	}
	wg.Wait()
}
