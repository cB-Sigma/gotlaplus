// Package cockroachc13b7170 models a data race fixed in CockroachDB's
// gossip tests.
//
//	Upstream: https://github.com/cockroachdb/cockroach/commit/13b7170638509279be231aa23c714c91635e9ac6
//	Kind:     data race (a field read without the lock that guards its writes)
//
// The test's storage keeps the bootstrap info behind a mutex, and gossip
// writes to it from its bootstrap goroutine through WriteBootstrapInfo. When
// the test found fewer addresses than expected it printed the info by reading
// the field directly, without the mutex, while gossip could still be writing.
// The fix adds an Info method that takes the lock and uses it in the message.
package cockroachc13b7170

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is the end of TestGossipStorage with gossip still running. With
// fixed true the failure message reads the info under the storage's mutex.
func Model(fixed bool) func() {
	return func() {
		info := race.New("testStorage.info")
		storageMu := tla.NewMutex("testStorage")

		tla.GoNamed("gossip bootstrap", func() {
			// WriteBootstrapInfo
			storageMu.Lock()
			info.Write()
			storageMu.Unlock()
		})

		// Len is a proper accessor.
		storageMu.Lock()
		info.Read()
		storageMu.Unlock()

		// The count was wrong, so the test formats the addresses for
		// t.Fatalf.
		if fixed {
			storageMu.Lock()
			info.Read()
			storageMu.Unlock()
		} else {
			info.Read()
		}
	}
}
