// kubernetes81091 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/81091
//
// The scheduler runs its filter plugins for many nodes in parallel. A fake
// filter plugin used in tests counted its calls with a plain
// numFilterCalled++, so workers checking different nodes read and wrote the
// counter at the same time.
// The fix makes the counter an int32 updated with atomic.AddInt32.
//
// want: ok
package main

import (
	"sync"
	"sync/atomic"
)

const nodes = 2

type FakeFilterPlugin struct {
	numFilterCalled int32
}

func (pl *FakeFilterPlugin) Filter() {
	atomic.AddInt32(&pl.numFilterCalled, 1)
}

// findNodesThatFit checks every node with a pool of workers.
func findNodesThatFit(pl *FakeFilterPlugin) {
	toProcess := make(chan int, nodes)
	for i := 0; i < nodes; i++ {
		toProcess <- i
	}
	close(toProcess)

	var wg sync.WaitGroup
	wg.Add(nodes)
	for i := 0; i < nodes; i++ {
		go func() {
			defer wg.Done()
			for range toProcess {
				pl.Filter()
			}
		}()
	}
	wg.Wait()
}

func main() {
	pl := &FakeFilterPlugin{}
	findNodesThatFit(pl)
	if pl.numFilterCalled != nodes {
		panic("numFilterCalled does not match the number of nodes")
	}
}
