// cockroach1462 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/1462
//
// A multiraft test transport ran a worker that published an event for every
// message on an unbuffered channel, and that send did not watch the stopper.
// The reader of the events did watch it and returned as soon as the stopper
// was told to stop. If the worker was about to send at that moment it
// blocked for ever, and Stop never returned because it waits for every
// worker.
// The fix handles each message as a stopper task: Stop first waits for
// running tasks while the reader is still there, and tasks are refused once
// draining has begun.
//
// want: ok
package main

import "sync"

type Stopper struct {
	mu       sync.Mutex
	drained  *sync.Cond
	draining bool
	numTasks int
	stopper  chan struct{}
	stop     sync.WaitGroup // workers
}

func NewStopper() *Stopper {
	s := &Stopper{stopper: make(chan struct{})}
	s.drained = sync.NewCond(&s.mu)
	return s
}

func (s *Stopper) StartTask() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.draining {
		return false
	}
	s.numTasks++
	return true
}

func (s *Stopper) FinishTask() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.numTasks--
	s.drained.Broadcast()
}

func (s *Stopper) Stop() {
	s.mu.Lock()
	s.draining = true
	for s.numTasks > 0 {
		s.drained.Wait()
	}
	s.mu.Unlock()
	close(s.stopper)
	s.stop.Wait()
}

func main() {
	s := NewStopper()
	events := make(chan int)

	// The transport worker publishes an event for every message.
	s.stop.Add(1)
	go func() {
		defer s.stop.Done()
		for msg := 0; msg < 2; msg++ {
			select {
			case <-s.stopper:
				return
			default: // a message has arrived
			}
			if s.StartTask() {
				events <- msg
				s.FinishTask()
			}
		}
	}()

	// The event reader.
	s.stop.Add(1)
	go func() {
		defer s.stop.Done()
		for {
			select {
			case <-events:
			case <-s.stopper:
				return
			}
		}
	}()

	s.Stop()
}
