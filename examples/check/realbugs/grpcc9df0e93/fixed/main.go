// grpcc9df0e93 reproduces a data race that was fixed in grpc-go.
//
// Upstream: https://github.com/grpc/grpc-go/commit/9df0e935c037988e64e30498b6ecf3c7a99411a2
//
// The HTTP/2 client transport has no stream quota pool until the server
// first announces a limit on concurrent streams. handleSettings checked
// under the transport mutex whether the pool existed, unlocked, and then
// created and assigned it. NewStream looks at the same field under the mutex
// to decide whether it has to wait for quota, so its read could overlap that
// assignment. The fix creates the pool before the mutex is released.
//
// want: ok
package main

import "sync"

type quotaPool struct {
	c chan int
}

func newQuotaPool(q int) *quotaPool {
	qp := &quotaPool{c: make(chan int, 1)}
	qp.c <- q
	return qp
}

type http2Client struct {
	mu           sync.Mutex
	streamsQuota *quotaPool
	maxStreams   int
}

// handleSettings applies the server's limit on concurrent streams.
func (t *http2Client) handleSettings(limit int) {
	t.mu.Lock()
	reset := t.streamsQuota != nil
	if !reset {
		t.streamsQuota = newQuotaPool(limit)
	}
	t.maxStreams = limit
	t.mu.Unlock()
}

// NewStream reports whether the new stream has to wait for quota.
func (t *http2Client) NewStream() bool {
	t.mu.Lock()
	checkStreamsQuota := t.streamsQuota != nil
	t.mu.Unlock()
	return checkStreamsQuota
}

func main() {
	t := &http2Client{}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		// The first SETTINGS frame with a stream limit arrives.
		t.handleSettings(100)
	}()
	// An RPC opens a stream meanwhile.
	t.NewStream()
	wg.Wait()
}
