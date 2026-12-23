// mobyc378f065 reproduces a double close that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/commit/378f0657f963fa6c854643571e4fe83628466c01
//
// The log Copier's Close and LogWatcher.Close tried to be idempotent by
// first polling the channel with a select and closing it in the default
// branch. That is only safe from a single goroutine: two callers can both
// find the channel open and both close it.
// The fix wraps the close in a sync.Once.
//
// want: ok
package main

import "sync"

type Copier struct {
	closed    chan struct{}
	closeOnce sync.Once
}

// Close closes the copier.
func (c *Copier) Close() {
	c.closeOnce.Do(func() {
		close(c.closed)
	})
}

func main() {
	c := &Copier{closed: make(chan struct{})}

	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			c.Close()
		}()
	}
	wg.Wait()
}
