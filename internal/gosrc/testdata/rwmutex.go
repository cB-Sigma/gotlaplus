// want: ok
package main

import "sync"

var (
	mu    sync.RWMutex
	value int
)

func read(wg *sync.WaitGroup) {
	defer wg.Done()
	mu.RLock()
	v := value
	mu.RUnlock()
	if v != 0 && v != 7 {
		panic("torn read")
	}
}

func main() {
	var wg sync.WaitGroup
	wg.Add(3)
	go read(&wg)
	go read(&wg)
	go func() {
		defer wg.Done()
		mu.Lock()
		value = 3
		value = 7
		mu.Unlock()
	}()
	wg.Wait()
}
