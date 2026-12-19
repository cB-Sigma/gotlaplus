// Package istio8967 models a data race fixed in Galley's file system source.
//
//	Upstream: https://github.com/istio/istio/pull/8967
//	Kind:     data race
//
// Start launches a goroutine that loops over a select on the watcher's
// events and on the source's donec channel, reading the donec field each
// time round. Stop closed donec and then set the field to nil, with nothing
// to order that write against the goroutine's reads. A goroutine that picks
// up the nil channel also never sees the close. The fix deletes the
// assignments in Stop and leaves the closed channel in place.
package istio8967

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is Start followed by one file event and Stop. With fixed true Stop
// no longer clears the donec field.
func Model(fixed bool) func() {
	return func() {
		donecField := race.New("fsSource.donec")
		donec := tla.NewChan[struct{}]("donec", 0)
		events := tla.NewChan[string]("watcher events", 1)

		// Start.
		tla.GoNamed("source", func() {
			running := true
			for running {
				// Evaluating the select reads s.donec.
				donecField.Read()
				tla.Select(
					events.OnRecv(func(string, bool) {}),
					donec.OnRecv(func(struct{}, bool) { running = false }),
				)
			}
		})

		events.Send("file changed")

		// Stop.
		donec.Close()
		if !fixed {
			donecField.Write()
		}
	}
}
