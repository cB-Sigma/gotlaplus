// want: invariant: StockNeverNegative is false
package main

import "sync"

type Item struct{ Stock int }

type Store interface{ Take(name string) }

type mem struct {
	mu    sync.Mutex
	items map[string]*Item
}

func (m *mem) Take(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[name].Stock--
}

var (
	s      Store = &mem{items: map[string]*Item{"pen": {Stock: 1}}}
	spares       = []*Item{{Stock: 3}, {}}
	grid         = [][]int{{1, 2}, {3}}
)

// The rule reaches the state through a type assertion.
func StockNeverNegative() bool { return s.(*mem).items["pen"].Stock >= 0 }

func main() {
	if spares[0].Stock != 3 || spares[1].Stock != 0 || grid[1][0] != 3 {
		panic("literals with the element type left out")
	}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Take("pen")
		}()
	}
	wg.Wait()
}
