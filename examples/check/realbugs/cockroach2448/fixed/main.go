// cockroach2448 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/2448
//
// The MultiRaft loop sent every committed membership change to the store on
// an unbuffered events channel. The store handled an event by running its
// callback, which sends on a callback channel that only the MultiRaft loop
// reads. If a second entry committed while the store was still busy with the
// first, MultiRaft blocked sending the second event and the store blocked
// sending the callback.
// The fix queues events inside the MultiRaft loop and offers the whole batch
// as one more case of its select, so the loop keeps serving callbacks while
// events are waiting.
//
// want: ok
package main

import "sync"

const commits = 2

type MultiRaft struct {
	Events       chan []int
	callbackChan chan func()
	ready        chan int // committed membership changes
	stopper      chan struct{}
}

func (m *MultiRaft) start() {
	var pendingEvents []int
	for {
		// A nil channel is never ready, so the batch is only offered when
		// there is one.
		var eventsChan chan []int
		if len(pendingEvents) > 0 {
			eventsChan = m.Events
		}
		select {
		case <-m.stopper:
			return
		case cb := <-m.callbackChan:
			cb()
		case entry := <-m.ready:
			pendingEvents = append(pendingEvents, entry)
		case eventsChan <- pendingEvents:
			pendingEvents = nil
		}
	}
}

// processRaft is the store's loop.
func (m *MultiRaft) processRaft(applied *sync.WaitGroup) {
	for {
		select {
		case batch := <-m.Events:
			for range batch {
				// Apply the change, then hand the callback back to MultiRaft.
				select {
				case m.callbackChan <- func() { applied.Done() }:
				case <-m.stopper:
					return
				}
			}
		case <-m.stopper:
			return
		}
	}
}

func main() {
	m := &MultiRaft{
		Events:       make(chan []int),
		callbackChan: make(chan func()),
		ready:        make(chan int, commits),
		stopper:      make(chan struct{}),
	}
	var applied sync.WaitGroup
	applied.Add(commits)
	for i := 0; i < commits; i++ {
		m.ready <- i
	}

	go m.start()
	go m.processRaft(&applied)

	// The node shuts down once both changes have been fully applied.
	applied.Wait()
	close(m.stopper)
}
