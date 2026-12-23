// mobycb324784 reproduces a data race that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/b32478488ce6d373e44bb8a6c9cb986c773ad48e
//
// BytesPipe.Read waits under the pipe's mutex until there is data or the
// pipe has been closed. On the closed path it unlocked the mutex and then
// returned bp.closeErr, reading the field once more without the lock.
// CloseWithError writes that field under the mutex, so a second close racing
// with the return was a data race. The fix copies the error
// before unlocking.
//
// want: ok
package main

import (
	"errors"
	"sync"
)

type BytesPipe struct {
	mu       sync.Mutex
	wait     *sync.Cond
	bufLen   int
	closeErr error
}

func (bp *BytesPipe) Read() (int, error) {
	bp.mu.Lock()
	if bp.bufLen == 0 {
		if bp.closeErr != nil {
			err := bp.closeErr
			bp.mu.Unlock()
			return 0, err
		}
		bp.wait.Wait()
		if bp.bufLen == 0 && bp.closeErr != nil {
			err := bp.closeErr
			bp.mu.Unlock()
			return 0, err
		}
	}
	bp.mu.Unlock()
	return bp.bufLen, nil
}

func (bp *BytesPipe) CloseWithError(err error) {
	bp.mu.Lock()
	if err != nil {
		bp.closeErr = err
	} else {
		bp.closeErr = errors.New("EOF")
	}
	bp.wait.Broadcast()
	bp.mu.Unlock()
}

func main() {
	bp := &BytesPipe{}
	bp.wait = sync.NewCond(&bp.mu)
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		bp.Read()
	}()
	go func() {
		defer wg.Done()
		bp.CloseWithError(nil)
	}()
	go func() {
		defer wg.Done()
		bp.CloseWithError(errors.New("closed by the writer"))
	}()
	wg.Wait()
}
