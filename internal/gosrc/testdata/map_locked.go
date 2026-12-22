// want: ok
package main

import "sync"

type registry struct {
	mu    sync.Mutex
	names map[int]string
}

func (r *registry) add(id int, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.names[id] = name
}

var reg = &registry{names: map[int]string{}}

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reg.add(i, "worker")
		}()
	}
	wg.Wait()
	if len(reg.names) != 2 {
		panic("an entry is missing")
	}
}
