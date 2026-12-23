// etcd8194 reproduces a data race that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/8194
//
// Every lessor starts a loop that looks at the package variable
// leaseRevokeRate on each pass. The lessor tests created lessors and never
// stopped them, so those loops were still running when a later test changed
// leaseRevokeRate for its own purposes.
// The fix adds "defer le.Stop()" to the tests; Stop closes the lessor's stop
// channel and waits for the loop to exit.
//
// want: ok
package main

import "time"

// leaseRevokeRate is the maximum number of leases to revoke per second.
var leaseRevokeRate = 1000

type lessor struct {
	revokeLimit int
	stopC       chan struct{}
	doneC       chan struct{}
}

func newLessor() *lessor {
	l := &lessor{
		stopC: make(chan struct{}),
		doneC: make(chan struct{}),
	}
	go l.runLoop()
	return l
}

func (le *lessor) runLoop() {
	defer close(le.doneC)

	for {
		// The loop runs twice a second, so it may revoke half the rate.
		le.revokeLimit = leaseRevokeRate / 2

		select {
		case <-time.After(500 * time.Millisecond):
		case <-le.stopC:
			return
		}
	}
}

func (le *lessor) Stop() {
	close(le.stopC)
	<-le.doneC
}

func TestLessorGrant() {
	le := newLessor()
	defer le.Stop()
	_ = le
}

func TestLessorRenewExtendPileup() {
	oldRevokeRate := leaseRevokeRate
	defer func() { leaseRevokeRate = oldRevokeRate }()
	leaseRevokeRate = 10
}

func main() {
	// "go test" runs the tests one after the other.
	TestLessorGrant()
	TestLessorRenewExtendPileup()
}
