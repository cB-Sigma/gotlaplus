// grpc1859 reproduces a deadlock that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/1859
//
// Write in the HTTP/2 transport first takes quota from the connection-wide
// send quota pool and then from the local send quota. The second step fails
// if the stream has been ended in the meantime, for example by a reset from
// the server. On that error path Write returned without putting the
// connection-wide quota back, so later writes on other streams of the
// connection waited for it for ever. The fix adds the acquired quota back
// before returning the error.
//
// want: ok
package main

import (
	"errors"
	"sync"
)

var errStreamDone = errors.New("the stream is done")

// quotaPool holds its quota in a channel: receiving acquires it and add
// gives it back.
type quotaPool struct {
	c chan int
}

func newQuotaPool(q int) *quotaPool {
	qb := &quotaPool{c: make(chan int, 1)}
	qb.c <- q
	return qb
}

func (qb *quotaPool) add(v int) { qb.c <- v }

func (qb *quotaPool) acquire() <-chan int { return qb.c }

type Stream struct {
	done chan struct{}
}

type http2Client struct {
	sendQuotaPool  *quotaPool
	localSendQuota *quotaPool
}

// Write sends one frame on the stream.
func (t *http2Client) Write(s *Stream) error {
	var tq, ltq int
	select {
	case tq = <-t.sendQuotaPool.acquire():
	case <-s.done:
		return errStreamDone
	}
	select {
	case ltq = <-t.localSendQuota.acquire():
	case <-s.done:
		t.sendQuotaPool.add(tq)
		return errStreamDone
	}
	// The frame is flushed, which frees the local quota, and the peer's
	// window update refills the connection quota.
	t.localSendQuota.add(ltq)
	t.sendQuotaPool.add(tq)
	return nil
}

func main() {
	// Both pools hold enough for one frame.
	t := &http2Client{sendQuotaPool: newQuotaPool(1), localSendQuota: newQuotaPool(1)}
	s1 := &Stream{done: make(chan struct{})}
	s2 := &Stream{done: make(chan struct{})}
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		// The server resets the first stream: its message is too large.
		close(s1.done)
	}()
	go func() {
		defer wg.Done()
		t.Write(s1)
	}()
	go func() {
		defer wg.Done()
		t.Write(s2)
	}()
	wg.Wait()
}
