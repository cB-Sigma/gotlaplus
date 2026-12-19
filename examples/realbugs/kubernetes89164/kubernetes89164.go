// Package kubernetes89164 models a data race fixed in a Kubernetes apiserver
// test.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/89164
//	Kind:     data race (test calls a method reserved for the dispatch goroutine)
//
// The Cacher has one goroutine that dispatches events to watchers. Its
// dispatchEvent method resets the watchersBuffer slice under the cacher lock
// and then walks it without the lock, which is safe only because nobody else
// calls it. A test called dispatchEvent directly from its own goroutine, and
// that call could overlap one made by the cacher's goroutine, for instance
// when its bookmark timer fired. The fix makes the test call processEvent,
// which queues the event for the dispatch goroutine instead.
package kubernetes89164

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is the test and the cacher's dispatch goroutine. With fixed true the
// test hands its event to that goroutine, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		lock := tla.NewRWMutex("cacher lock")
		watchersBuffer := race.New("watchersBuffer")
		incoming := tla.NewChan[string]("incoming", 1)
		stop := tla.NewChan[struct{}]("stop", 0)

		dispatchEvent := func() {
			lock.Lock()
			watchersBuffer.Write() // startDispatching resets the buffer
			lock.Unlock()

			watchersBuffer.Read() // walked without the lock
		}

		dispatcher := tla.NewWaitGroup("dispatcher")
		dispatcher.Go(func() {
			// The bookmark timer may fire once while the test runs.
			if timerFired := tla.Choose(false, true); timerFired {
				dispatchEvent()
			}
			for stopped := false; !stopped; {
				tla.Select(
					incoming.OnRecv(func(string, bool) { dispatchEvent() }),
					stop.OnRecv(func(struct{}, bool) { stopped = true }),
				)
			}
		})

		test := tla.NewWaitGroup("test")
		test.Go(func() {
			if fixed {
				incoming.Send("bookmark") // processEvent
			} else {
				dispatchEvent()
			}
		})
		test.Wait()

		stop.Close()
		dispatcher.Wait()
	}
}
