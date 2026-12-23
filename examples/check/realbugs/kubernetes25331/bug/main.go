// kubernetes25331 reproduces a goroutine leak that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/25331
//
// When the watch failed, the etcd3 watcher's watchChan.run cancelled its
// context and then sent the error to the result channel so the user would
// see it. A user who had already stopped reading, which is what the
// reflector does when it calls Stop, never received it, and cancelling the
// context could not help because the send did not look at the context.
//
// want: goroutine leak
package main

import (
	"context"
	"errors"
)

type watchChan struct {
	ctx        context.Context
	cancel     context.CancelFunc
	resultChan chan string
	errChan    chan error
}

func (wc *watchChan) run() {
	select {
	case err := <-wc.errChan:
		errResult := "error: " + err.Error()
		wc.cancel()
		// The error result is meant to reach the user before ResultChan
		// is closed.
		wc.resultChan <- errResult
	case <-wc.ctx.Done():
	}
}

// Stop is called by the user when it is no longer interested.
func (wc *watchChan) Stop() {
	wc.cancel()
}

func main() {
	wc := &watchChan{
		resultChan: make(chan string),
		errChan:    make(chan error),
	}
	wc.ctx, wc.cancel = context.WithCancel(context.Background())
	go wc.run()

	// The watch fails, then the user stops without reading any result.
	wc.errChan <- errors.New("watch failed")
	wc.Stop()
}
