// istio17860 reproduces a deadlock that was fixed in Istio.
//
// Upstream: https://github.com/istio/istio/pull/17860
//
// The pilot agent's Restart took the agent mutex and, still holding it,
// waited for the current Envoy epoch to go live before starting the next
// one. If that Envoy exited instead, the agent's run loop received the exit
// status but needed the same mutex to remove the epoch, so it could not make
// progress, and Restart kept waiting for a process that was gone. Upstream a
// 20 second timer eventually ended the wait; it is left out here.
//
// want: deadlock
package main

import (
	"context"
	"math/rand"
	"sync"
)

type agent struct {
	mutex        sync.Mutex
	activeEpochs map[int]bool
	statusCh     chan int

	// live is closed when Envoy epoch 0 answers its liveness probe.
	live chan struct{}
}

// waitUntilLive waits for the previous epoch to go live.
func (a *agent) waitUntilLive() {
	<-a.live
}

// Restart starts a new Envoy epoch.
func (a *agent) Restart(epoch int, runEnvoy func()) {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	hasActiveEpoch := len(a.activeEpochs) > 0
	a.activeEpochs[epoch] = true
	if hasActiveEpoch {
		a.waitUntilLive()
	}
	runEnvoy()
}

// Run handles Envoy exits until none are left.
func (a *agent) Run(ctx context.Context) {
	for {
		select {
		case epoch := <-a.statusCh:
			a.mutex.Lock()
			delete(a.activeEpochs, epoch)
			active := len(a.activeEpochs)
			a.mutex.Unlock()
			if active == 0 {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func main() {
	a := &agent{
		activeEpochs: map[int]bool{},
		statusCh:     make(chan int),
		live:         make(chan struct{}),
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.Run(ctx)

	// The first config arrives and Envoy epoch 0 is started. It either
	// becomes live or exits with an error.
	a.Restart(0, func() {
		go func() {
			if rand.Intn(2) == 0 {
				close(a.live)
				return
			}
			a.statusCh <- 0
		}()
	})

	// A second config arrives.
	a.Restart(1, func() {})
}
