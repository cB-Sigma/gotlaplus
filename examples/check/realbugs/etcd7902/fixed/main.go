// etcd7902 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/7902
//
// The election stress runner drove every client through rounds of acquire,
// validate and release, wrapping validate and release in one shared mutex.
// In the election test a follower's release waits for the leader to announce
// the next round by closing a channel, and the leader does that in its own
// release. A follower that got the mutex first waited for the leader while
// the leader waited for the mutex.
// The fix removes the shared mutex from the round loop and leaves locking to
// the runners that need it.
//
// want: ok
package main

import "sync"

type roundClient struct {
	acquire  func() error
	validate func() error
	release  func() error
}

func doRounds(rcs []roundClient, rounds int) {
	var wg sync.WaitGroup

	wg.Add(len(rcs))
	for i := range rcs {
		go func(rc *roundClient) {
			defer wg.Done()
			for j := 0; j < rounds; j++ {
				if err := rc.acquire(); err != nil {
					panic(err)
				}
				if err := rc.validate(); err != nil {
					panic(err)
				}
				if err := rc.release(); err != nil {
					panic(err)
				}
			}
		}(&rcs[i])
	}
	wg.Wait()
}

func main() {
	// nextc is closed by the leader to start the next round.
	nextc := make(chan struct{})
	ok := func() error { return nil }

	rcs := []roundClient{
		{ // the leader
			acquire:  ok,
			validate: ok,
			release: func() error {
				close(nextc)
				return nil
			},
		},
		{ // a follower
			acquire:  ok,
			validate: ok,
			release: func() error {
				<-nextc
				return nil
			},
		},
	}
	doRounds(rcs, 1)
}
