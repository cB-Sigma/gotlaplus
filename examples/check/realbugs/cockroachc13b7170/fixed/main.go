// cockroachc13b7170 reproduces a data race that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/commit/13b7170638509279be231aa23c714c91635e9ac6
//
// The gossip test's storage keeps the bootstrap info behind a mutex, and
// gossip writes to it from its bootstrap goroutine through
// WriteBootstrapInfo. When the test found fewer addresses than expected it
// printed the info by reading the field directly, without the mutex, while
// gossip could still be writing.
// The fix adds an Info method that takes the lock and uses it in the
// message.
//
// want: ok
package main

import (
	"fmt"
	"sync"
)

type BootstrapInfo struct {
	Addresses []string
}

type testStorage struct {
	sync.Mutex
	info BootstrapInfo
}

func (ts *testStorage) WriteBootstrapInfo(info BootstrapInfo) {
	ts.Lock()
	defer ts.Unlock()
	ts.info = info
}

func (ts *testStorage) Len() int {
	ts.Lock()
	defer ts.Unlock()
	return len(ts.info.Addresses)
}

func (ts *testStorage) Info() BootstrapInfo {
	ts.Lock()
	defer ts.Unlock()
	return ts.info
}

func main() {
	ts := &testStorage{}

	// Gossip stores what it has learned from its bootstrap goroutine.
	go ts.WriteBootstrapInfo(BootstrapInfo{Addresses: []string{"n1", "n2"}})

	// TestGossipStorage expects three addresses.
	if ts.Len() != 3 {
		_ = fmt.Sprintf("expected 3 addresses, got %d", len(ts.Info().Addresses))
	}
}
