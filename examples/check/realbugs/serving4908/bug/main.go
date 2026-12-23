// serving4908 reproduces a data race that was fixed in Knative Serving.
//
// Upstream: https://github.com/knative/serving/pull/4908
//
// The activator's revision watcher probed each destination in its own
// goroutine. Every probe goroutine reported its result on a channel and only
// then logged a failure. The watcher went on as soon as it had the results,
// so the test could finish while a probe goroutine was still inside the test
// logger, which reads state of testing.T that the test runner writes when
// the test ends.
//
// want: data race
package main

import "math/rand"

// T stands for testing.T.
type T struct {
	done bool
}

// Logf is the test logger: it checks that the test is still running.
func (t *T) Logf(msg string) {
	if t.done {
		panic("Log in goroutine after the test has completed")
	}
}

const destinations = 2

func checkDests(t *T) {
	healthStatesCh := make(chan bool, destinations)
	for d := 0; d < destinations; d++ {
		go func() {
			// The probe either succeeds or fails.
			healthy := rand.Intn(2) == 0
			healthStatesCh <- healthy
			if !healthy {
				t.Logf("Failed to probe")
			}
		}()
	}
	for d := 0; d < destinations; d++ {
		<-healthStatesCh
	}
}

func main() {
	t := &T{}
	watcherDone := make(chan struct{})
	go func() {
		checkDests(t)
		close(watcherDone)
	}()
	// The test waits for the watcher and returns; the test runner then
	// marks the test as done.
	<-watcherDone
	t.done = true
}
