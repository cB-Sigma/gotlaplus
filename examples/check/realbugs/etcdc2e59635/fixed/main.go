// etcdc2e59635 reproduces an order violation that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/2e59635bea6a105581087bb93f68186f35cb0263
//
// An idle peer posted each message from a fresh goroutine and counted those
// goroutines in a WaitGroup so that stop could wait for them. The Add was
// the first statement of the new goroutine instead of coming before the go
// statement. A stop that ran before the goroutine was scheduled saw a zero
// counter and returned while the post was still to come.
// The fix moves the Add in front of the go statement.
//
// want: ok
package main

import (
	"sync"
	"sync/atomic"
)

type peer struct {
	wg     sync.WaitGroup
	posted atomic.Int32
}

// post sends one message to the remote member.
func (p *peer) post(d []byte) {
	p.posted.Add(1)
}

func (p *peer) send(d []byte) {
	p.wg.Add(1)
	go func() {
		p.post(d)
		p.wg.Done()
	}()
}

// stop waits for the posts in flight.
func (p *peer) stop() {
	p.wg.Wait()
}

func main() {
	p := &peer{}
	p.send([]byte("msg"))
	p.stop()
	if p.posted.Load() != 1 {
		panic("stop returned before the post had finished")
	}
}
