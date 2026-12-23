// mobyc4e262f6 reproduces an order violation that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/4e262f63876018ca78d54a98eee3f533352b0ac9
//
// Closing a container's stdin must be reported to containerd, but only after
// the container has started, so the close handler waited in a select for
// either "ready" or the cancellation of the start call's context. When stdin
// was closed late both were already true, the select picked one at random,
// and half the time the close event was never sent. The fix waits for
// either, then checks ready again on its own.
//
// want: ok
package main

func main() {
	ready := make(chan struct{})
	ctxDone := make(chan struct{})
	handlerDone := make(chan struct{})
	closeSent := false

	// The stdin close handler.
	go func() {
		select {
		case <-ready:
		case <-ctxDone:
		}
		select {
		case <-ready:
			// sendCloseStdin
			closeSent = true
		default:
		}
		close(handlerDone)
	}()

	// start: containerd has created the container.
	close(ready)
	// start returns and its deferred cancel runs.
	close(ctxDone)

	<-handlerDone
	if !closeSent {
		panic("the container started but the stdin close was never sent")
	}
}
