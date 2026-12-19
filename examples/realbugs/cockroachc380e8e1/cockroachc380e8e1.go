// Package cockroachc380e8e1 models a data race fixed in CockroachDB's range
// statistics.
//
//	Upstream: https://github.com/cockroachdb/cockroach/commit/380e8e1dcee91861a8a96aa6a0600c1d8500c902
//	Kind:     data race (one method of a mutex-guarded struct forgot the lock)
//
// rangeStats embeds a mutex, and its getters lock it before reading the
// stats. MergeMVCCStats, which runs after every write command to fold the
// command's stats into the totals, read and updated the same fields without
// taking the lock. The fix locks the mutex for the whole of MergeMVCCStats.
package cockroachc380e8e1

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is one merge running next to one getter. With fixed true the merge
// holds the stats mutex.
func Model(fixed bool) func() {
	return func() {
		stats := race.New("rangeStats.MVCCStats")
		statsMu := tla.NewMutex("rangeStats")

		tla.GoNamed("MergeMVCCStats", func() {
			if fixed {
				statsMu.Lock()
				defer statsMu.Unlock()
			}
			// Work out the intent age from LastUpdateNanos, then add the
			// command's stats to the totals.
			stats.Read()
			stats.Write()
		})

		// GetSize
		statsMu.Lock()
		stats.Read()
		statsMu.Unlock()
	}
}
