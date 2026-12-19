// Package mobyc58befe3 models a deadlock in an early Docker's CmdStream.
//
//	Upstream: https://github.com/moby/moby/commit/58befe3081726ef74ea09198cd9488fb42c51f51
//	Kind:     deadlock (two pipes drained one after the other)
//
// CmdStream runs a command and returns its standard output as a stream. One
// goroutine copied stdout to the caller until end of file and only then read
// stderr. A command that wrote more to stderr than the pipe buffer holds
// blocked in that write, so it never closed stdout, and the goroutine never
// got to stderr. The fix reads stderr in a second goroutine that hands the
// collected text over on a channel.
package mobyc58befe3

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a command that writes two chunks to stderr and then one to
// stdout, with pipe buffers of one chunk. With fixed true stderr has its own
// reader goroutine.
func Model(fixed bool) func() {
	return func() {
		stdout := tla.NewChan[string]("stdoutPipe", 1)
		stderr := tla.NewChan[string]("stderrPipe", 1)
		exited := tla.NewChan[struct{}]("cmdExited", 0)
		stream := tla.NewChan[string]("streamToCaller", 0)

		tla.GoNamed("command", func() {
			stderr.Send("warning 1")
			stderr.Send("warning 2")
			stdout.Send("hello")
			// Exiting closes the write ends of both pipes.
			stderr.Close()
			stdout.Close()
			exited.Close()
		})

		readAllStderr := func() int {
			n := 0
			for range stderr.All() {
				n++
			}
			return n
		}
		copyStdout := func() {
			for chunk := range stdout.All() {
				stream.Send(chunk)
			}
		}

		if fixed {
			errChan := tla.NewChan[int]("errChan", 0)
			tla.GoNamed("stderrReader", func() {
				errChan.Send(readAllStderr())
			})
			tla.GoNamed("stdoutCopier", func() {
				copyStdout()
				errChan.Recv()
				exited.Recv() // cmd.Wait()
				stream.Close()
			})
		} else {
			tla.GoNamed("stdoutCopier", func() {
				copyStdout()
				readAllStderr()
				exited.Recv() // cmd.Wait()
				stream.Close()
			})
		}

		// The caller reads the stream to its end.
		for range stream.All() {
		}
	}
}
