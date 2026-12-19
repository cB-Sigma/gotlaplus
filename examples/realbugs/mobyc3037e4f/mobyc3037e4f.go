// Package mobyc3037e4f models a goroutine leak in Docker's v2 image pull.
//
//	Upstream: https://github.com/moby/moby/commit/3037e4f7c4eec06cf3a5afca6f58ec58b4bdd63e
//	Kind:     goroutine leak (a reader of a pipe that is never closed)
//
// pullV2Tag sends download progress through an io.Pipe, and a goroutine
// copies the read end to the client. When the pull failed, a deferred
// function closed the write end with an error, which also ended the copy.
// When the pull succeeded nothing closed the pipe, so the copying goroutine
// stayed blocked in Read after every successful pull. The fix closes the
// write end in the success case too.
package mobyc3037e4f

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one pull that writes a little progress and then succeeds or
// fails. The pipe is an unbuffered channel; closing the channel stands for
// closing the write end. With fixed true the pipe is closed on success too.
func Model(fixed bool) func() {
	return func() {
		pipe := tla.NewChan[string]("progressPipe", 0)

		tla.GoNamed("progressCopier", func() {
			// io.Copy(out, pipeReader)
			for range pipe.All() {
			}
		})

		// pullV2Tag
		pipe.Send("pulling layer")
		failed := tla.Choose(false, true)
		if !failed {
			pipe.Send("pull complete")
		}

		// The deferred cleanup.
		if failed {
			pipe.Close() // CloseWithError("download canceled")
		} else if fixed {
			pipe.Close()
		}
	}
}
