// Package moby18412 models a data race fixed in Docker's integration test
// helpers.
//
//	Upstream: https://github.com/moby/moby/pull/18412
//	Kind:     data race (a goroutine writes a named result after the function returned)
//
// RunCommandWithOutputForDuration waited for a command in a goroutine, and
// that goroutine stored the exit code straight into the function's named
// result before reporting on a channel. When the timeout won, the function
// returned and its caller read the exit code while the goroutine could
// still be writing it. The goroutine was also stuck for ever on its
// unbuffered send. The fix sends the exit code and error together over a
// channel with a buffer of one, and only the function itself assigns its
// results.
package moby18412

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

type exitInfo struct {
	exitCode int
}

// Model is one call and the caller's look at the results. With fixed true
// the waiting goroutine hands its results over the channel.
func Model(fixed bool) func() {
	return func() {
		exitCode := race.New("exitCode result")
		capacity := 0
		if fixed {
			capacity = 1
		}
		done := tla.NewChan[exitInfo]("done", capacity)

		tla.GoNamed("cmd.Wait", func() {
			// The command exits.
			if !fixed {
				exitCode.Write()
			}
			done.Send(exitInfo{exitCode: 0})
		})

		// Either the timeout fires first or the command is done.
		if timedOut := tla.Choose(false, true); !timedOut {
			done.Recv()
			if fixed {
				exitCode.Write()
			}
		}

		// The function has returned; the caller checks the exit code.
		exitCode.Read()
	}
}
