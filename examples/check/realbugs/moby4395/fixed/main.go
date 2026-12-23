// moby4395 reproduces a goroutine leak that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/4395
//
// utils.Go ran a function in a goroutine and returned a channel that would
// carry its result. The channel was unbuffered, so if the caller gave up on
// the result, for example because another job had already failed, the
// goroutine stayed blocked on its send.
// The fix gives the channel a buffer of one.
//
// want: ok
package main

import "math/rand"

// Go runs f in a goroutine and returns a channel for its result.
func Go(f func() error) chan error {
	ch := make(chan error, 1)
	go func() {
		ch <- f()
	}()
	return ch
}

func main() {
	errors := Go(func() error {
		// Copy the stream.
		return nil
	})

	// The caller returns early on some paths and never looks at the
	// channel.
	if rand.Intn(2) == 0 {
		return
	}
	<-errors
}
