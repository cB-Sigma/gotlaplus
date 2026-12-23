// istio8967 reproduces a data race that was fixed in Istio.
//
// Upstream: https://github.com/istio/istio/pull/8967
//
// Start in Galley's file system source launches a goroutine that loops over
// a select on the watcher's events and on the source's donec channel,
// reading the donec field each time round. Stop closed donec and then set
// the field to nil, with nothing to order that write against the goroutine's
// reads. A goroutine that picks up the nil channel also never sees the close.
// The fix removes the assignment in Stop and leaves the closed channel in
// place.
//
// want: ok
package main

type fsSource struct {
	donec  chan struct{}
	events chan string
	seen   int
}

func (s *fsSource) Start() {
	s.donec = make(chan struct{})
	go func() {
		for {
			select {
			case <-s.events:
				s.seen++
			case <-s.donec:
				return
			}
		}
	}()
}

func (s *fsSource) Stop() {
	close(s.donec)
}

func main() {
	s := &fsSource{events: make(chan string, 1)}
	s.Start()
	s.events <- "file changed"
	s.Stop()
}
