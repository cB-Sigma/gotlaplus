// mobyc27b0604 reproduces a double close that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/commit/27b060492c483d61b76f18a529c94a71fdfc5312
//
// The integration tests watched the event stream in a goroutine with a
// matcher that closed a per-action channel when the expected event went by.
// When the test timed out, its error path fetched the events again and ran
// the same matcher over them, so the channel could be closed a second time.
//
// want: panic: close of closed channel
package main

import "time"

var testActions = map[string]chan bool{
	"start": make(chan bool),
}

// matchEventLine reports whether the line is the expected event and closes
// the channel of its action.
func matchEventLine(line string) bool {
	ch, ok := testActions[line]
	if ok {
		close(ch)
	}
	return ok
}

//F

func main() {
	// The observer: the event line arrives on the stream.
	go func() {
		matchEventLine("start")
	}()

	select {
	case <-time.After(5 * time.Second):
		// checkEventError lists the events again and looks for the
		// expected one with the same matcher.
		matchEventLine("start")
	case <-testActions["start"]:
	}
}
