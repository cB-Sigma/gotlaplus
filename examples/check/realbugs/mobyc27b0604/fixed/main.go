// mobyc27b0604 reproduces a double close that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/commit/27b060492c483d61b76f18a529c94a71fdfc5312
//
// The integration tests watched the event stream in a goroutine with a
// matcher that closed a per-action channel when the expected event went by.
// When the test timed out, its error path fetched the events again and ran
// the same matcher over them, so the channel could be closed a second time.
// The fix splits the matcher from the processing step: only the observer
// goroutine closes the channel, and the error path only matches.
//
// want: ok
package main

import "time"

var testActions = map[string]chan bool{
	"start": make(chan bool),
}

// matchEventLine reports whether the line is the expected event.
func matchEventLine(line string) bool {
	_, ok := testActions[line]
	return ok
}

// processEventMatch closes the channel of the action that was seen.
func processEventMatch(line string) {
	if ch, ok := testActions[line]; ok {
		close(ch)
	}
}

func main() {
	// The observer: the event line arrives on the stream.
	go func() {
		if matchEventLine("start") {
			processEventMatch("start")
		}
	}()

	select {
	case <-time.After(5 * time.Second):
		// checkEventError lists the events again and looks for the
		// expected one with the same matcher.
		matchEventLine("start")
	case <-testActions["start"]:
	}
}
