// Three philosophers, three forks. Everyone picks up the fork on their
// left first, so all three can end up holding one fork and waiting.
package main

import "sync"

var forks [3]sync.Mutex

func philosopher(i int, wg *sync.WaitGroup) {
	defer wg.Done()
	first, second := i, (i+1)%3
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
