// kubernetes13058 reproduces a WaitGroup misuse that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/13058
//
// A controller test counted handled events with a WaitGroup: the delete
// handler called Done, and the test called Add for the number of events it
// expected. The test started the controller and its event producers first
// and called Add afterwards, so the controller could handle an event and
// call Done while the counter was still zero, which panics. The fix calls
// Add before the controller is started.
//
// want: ok
package main

import "sync"

const threads = 2

func main() {
	var testDoneWG sync.WaitGroup
	events := make(chan int, threads)
	testDoneWG.Add(threads)

	// The controller calls the delete handler for every event it sees.
	go func() {
		for range events {
			testDoneWG.Done()
		}
	}()

	// Each producer creates and deletes one object.
	var wg sync.WaitGroup
	wg.Add(threads)
	for i := 0; i < threads; i++ {
		go func() {
			defer wg.Done()
			events <- i
		}()
	}

	wg.Wait()
	testDoneWG.Wait()
	close(events)
}
