// mobyc8f6a144 reproduces an order violation that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/8f6a14452dfd88aedc8ac9577a98c38a555baadc
//
// The API listeners do not accept connections until the activation channel
// is closed by the "acceptconnections" job. That channel was created by the
// "serveapi" job. If acceptconnections ran first it found a nil channel and
// had nothing to close; serveapi then created the channel and its listeners
// waited on it for ever. The fix creates the channel when the package is
// initialised.
//
// want: ok
package main

import "sync"

var activationLock = make(chan struct{})

func AcceptConnections() {
	// Close the lock so the listeners start accepting connections.
	close(activationLock)
}

func ServeApi() {
	// The listener's Accept waits for activation.
	<-activationLock
}

func main() {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		AcceptConnections()
	}()
	go func() {
		defer wg.Done()
		ServeApi()
	}()
	wg.Wait()
}
