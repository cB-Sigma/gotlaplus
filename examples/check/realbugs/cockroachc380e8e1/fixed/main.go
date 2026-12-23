// cockroachc380e8e1 reproduces a data race that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/commit/380e8e1dcee91861a8a96aa6a0600c1d8500c902
//
// rangeStats embeds a mutex, and its getters lock it before reading the
// stats. MergeMVCCStats, which runs after every write command to fold the
// command's stats into the totals, read and updated the same fields without
// taking the lock.
// The fix locks the mutex for the whole of MergeMVCCStats.
//
// want: ok
package main

import "sync"

type MVCCStats struct {
	KeyBytes, ValBytes int64
	IntentCount        int64
	IntentAge          int64
	LastUpdateNanos    int64
}

type rangeStats struct {
	sync.Mutex
	MVCCStats
}

// GetSize returns the range size as the sum of the key and value bytes.
func (rs *rangeStats) GetSize() int64 {
	rs.Lock()
	defer rs.Unlock()
	return rs.KeyBytes + rs.ValBytes
}

// MergeMVCCStats folds the stats of one command into the totals.
func (rs *rangeStats) MergeMVCCStats(ms *MVCCStats, nowNanos int64) {
	rs.Lock()
	defer rs.Unlock()
	// Age the existing intents up to now before adding the new stats.
	ms.IntentAge += rs.IntentCount * (nowNanos - rs.LastUpdateNanos)
	rs.KeyBytes += ms.KeyBytes
	rs.ValBytes += ms.ValBytes
	rs.IntentCount += ms.IntentCount
	rs.IntentAge += ms.IntentAge
	rs.LastUpdateNanos = nowNanos
}

func main() {
	rs := &rangeStats{}
	go rs.MergeMVCCStats(&MVCCStats{KeyBytes: 1, ValBytes: 2, IntentCount: 1}, 5)
	_ = rs.GetSize()
}
