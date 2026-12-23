// mobyc3037e4f reproduces a goroutine leak that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/commit/3037e4f7c4eec06cf3a5afca6f58ec58b4bdd63e
//
// pullV2Tag sends download progress through an io.Pipe, and a goroutine
// copies the read end to the client. When the pull failed, a deferred
// function closed the write end with an error, which also ended the copy.
// When the pull succeeded nothing closed the pipe, so the copying goroutine
// stayed blocked in Read after every successful pull.
// The fix closes the write end in the success case too.
//
// want: ok
package main

import (
	"errors"
	"math/rand"
)

// pipe stands for the io.Pipe: an unbuffered channel, where closing the
// channel is closing the write end.
type pipe chan string

func (p pipe) Write(s string) { p <- s }
func (p pipe) Close()         { close(p) }
func (p pipe) CloseWithError(err error) {
	close(p)
}

// download fetches the layers, which works or not.
func download(pipeWriter pipe) error {
	pipeWriter.Write("pulling layer")
	if rand.Intn(2) == 0 {
		return errors.New("download canceled")
	}
	pipeWriter.Write("pull complete")
	return nil
}

func pullV2Tag() (err error) {
	pipeWriter := make(pipe)
	go func() {
		// io.Copy(out, pipeReader)
		for range pipeWriter {
		}
	}()

	defer func() {
		if err != nil {
			pipeWriter.CloseWithError(err)
		}
	}()

	if err = download(pipeWriter); err != nil {
		return err
	}
	pipeWriter.Close()
	return nil
}

func main() {
	_ = pullV2Tag()
}
