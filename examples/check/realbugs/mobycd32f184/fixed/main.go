// mobycd32f184 reproduces an order violation that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/d32f184696519f909d1db56a060b39f0a08b41c5
//
// The port allocator hands out ports from a "fountain" channel fed by a
// background goroutine. That goroutine also created the channel, so an
// Acquire that ran before it had been scheduled read a nil channel field and
// waited on it for ever. The fix creates the channel in the constructor,
// before the goroutine is started.
//
// want: ok
package main

type PortAllocator struct {
	fountain chan int
	stop     chan struct{}
}

func (alloc *PortAllocator) runFountain() {
	// Upstream offers the whole port range for ever.
	for port := 49153; ; port++ {
		select {
		case alloc.fountain <- port:
		case <-alloc.stop:
			return
		}
	}
}

// Acquire takes the next port from the fountain.
func (alloc *PortAllocator) Acquire() int {
	return <-alloc.fountain
}

func newPortAllocator() *PortAllocator {
	allocator := &PortAllocator{
		fountain: make(chan int),
		stop:     make(chan struct{}),
	}
	go allocator.runFountain()
	return allocator
}

func main() {
	alloc := newPortAllocator()
	alloc.Acquire()
	close(alloc.stop)
}
