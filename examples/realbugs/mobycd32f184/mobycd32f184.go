// Package mobycd32f184 models a late initialisation in Docker's first port
// allocator.
//
//	Upstream: https://github.com/moby/moby/commit/d32f184696519f909d1db56a060b39f0a08b41c5
//	Kind:     order violation that ends in a deadlock (a channel is used before the goroutine that creates it has run)
//
// The allocator hands out ports from a "fountain" channel fed by a background
// goroutine. That goroutine also created the channel, so an Acquire that ran
// before it had been scheduled read a nil channel field and waited on it for
// ever. The fix creates the channel in the constructor, before the goroutine
// is started.
package mobycd32f184

import "github.com/cB-Sigma/gotlaplus/tla"

// Model creates an allocator and acquires one port from it.
func Model(fixed bool) func() {
	return func() {
		// With the fix the constructor has already made the channel.
		created := tla.NewVar("alloc.fountain != nil", fixed)
		fountain := tla.NewChan[int]("fountain", 0)
		nilChan := tla.NewChan[int]("nil channel", 0)
		stop := tla.NewChan[struct{}]("end of model", 0)

		tla.GoNamed("runFountain", func() {
			if !fixed {
				created.Store(true)
			}
			// The real loop offers ports for ever; one is enough here.
			tla.Select(
				fountain.OnSend(49153, func() {}),
				stop.OnRecv(func(struct{}, bool) {}),
			)
		})

		// Acquire(0) takes the next port from whatever channel the field
		// holds at this moment.
		if created.Load() {
			fountain.Recv()
		} else {
			nilChan.Recv()
		}
		stop.Close()
	}
}
