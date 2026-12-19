// Package lostupdate is the smallest useful model: two goroutines increment a
// shared counter. Without a lock the read and the write can interleave and
// one increment is lost.
package lostupdate

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

// Counter increments a shared counter from n goroutines. With locked false it
// has the bug.
func Counter(n int, locked bool) func() {
	return func() {
		count := tla.NewVar("count", 0)
		mu := tla.NewMutex("mu")
		var wg tla.WaitGroup

		for i := 0; i < n; i++ {
			wg.Go(func() {
				if locked {
					mu.Lock()
					defer mu.Unlock()
				}
				v := count.Load()
				count.Store(v + 1)
			})
		}

		wg.Wait()
		got := count.Load()
		tla.Assert(got == n, "lost update: count is %d after %d increments", got, n)
	}
}

func TestLockedCounterIsCorrect(t *testing.T) {
	tla.Check(t, Counter(3, true))
}

func TestUnlockedCounterLosesAnUpdate(t *testing.T) {
	res := tla.Run(Counter(2, false))
	if res.Violation == nil {
		t.Fatal("the checker did not find the lost update")
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))

	// The schedule is deterministic, so the counterexample can be pinned.
	if again := tla.RunReplay(res.Violation.Replay, Counter(2, false)); again.Violation == nil {
		t.Fatal("the recorded schedule no longer fails")
	}
}
