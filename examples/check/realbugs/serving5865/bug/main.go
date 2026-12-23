// serving5865 reproduces a send on a closed channel that was fixed in Knative Serving.
//
// Upstream: https://github.com/knative/serving/pull/5865
//
// Each revision watcher of the activator received endpoint updates on
// destsCh and, when it was told to stop, closed that same channel so the
// backends manager could tell it had finished. The manager's endpoints
// handler could still be sending an update at that moment, and a send on a
// closed channel panics.
//
// want: panic: send on closed channel
package main

import "context"

type revisionWatcher struct {
	destsCh chan string
}

func (rw *revisionWatcher) run(ctx context.Context) {
	defer close(rw.destsCh)
	for {
		select {
		case <-ctx.Done():
			return
		case <-rw.destsCh:
			// Probe the new destinations.
		}
	}
}

type revisionBackendsManager struct {
	ctx context.Context
	rw  *revisionWatcher
}

// endpointsUpdated is the informer's handler for an endpoints update.
func (rbm *revisionBackendsManager) endpointsUpdated(dest string) {
	rbm.rw.destsCh <- dest
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	rw := &revisionWatcher{destsCh: make(chan string)}
	rbm := &revisionBackendsManager{ctx: ctx, rw: rw}
	go rw.run(ctx)

	// On shutdown the manager waits for its watchers to finish.
	go func() {
		<-rbm.ctx.Done()
		<-rw.destsCh
	}()

	go rbm.endpointsUpdated("10.0.0.1")

	// The test cancels the context.
	cancel()
}
