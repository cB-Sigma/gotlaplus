// moby33293 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/33293
//
// The client's ContainerWait returns a result channel and an error channel
// to its caller. When the HTTP request failed up front, it sent the error on
// the error channel before returning it. The channel was unbuffered and the
// caller did not have it yet, so the send could never complete.
// The fix gives the error channel a buffer of one.
//
// want: ok
package main

import (
	"errors"
	"math/rand"
)

type ContainerWaitOKBody struct {
	StatusCode int
}

// post stands for the HTTP request to the daemon, which fails or goes
// through.
func post() error {
	if rand.Intn(2) == 0 {
		return errors.New("request failed")
	}
	return nil
}

func ContainerWait() (<-chan ContainerWaitOKBody, <-chan error) {
	resultC := make(chan ContainerWaitOKBody)
	errC := make(chan error, 1)

	if err := post(); err != nil {
		errC <- err
		return resultC, errC
	}

	go func() {
		resultC <- ContainerWaitOKBody{StatusCode: 0}
	}()
	return resultC, errC
}

func main() {
	resultC, errC := ContainerWait()
	select {
	case <-resultC:
	case <-errC:
	}
}
