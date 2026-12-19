package tla_test

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func counter(n int, locked bool) func() {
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
				count.Store(count.Load() + 1)
			})
		}
		tla.Invariant("count never exceeds workers", func() bool { return count.Load() <= n })
		wg.Wait()
		tla.Assert(count.Load() == n, "lost update: count is %d, want %d", count.Load(), n)
	}
}

func TestLostUpdate(t *testing.T) {
	res := tla.Run(counter(2, false))
	if res.Violation == nil || res.Violation.Kind != tla.AssertionFailed {
		t.Fatalf("want assertion failure, got %+v", res)
	}
	t.Log("\n" + res.Violation.Format(res))
	again := tla.RunReplay(res.Violation.Replay, counter(2, false))
	if again.Violation == nil || again.Violation.Message != res.Violation.Message {
		t.Fatalf("replay did not reproduce: %+v", again)
	}
}

func TestLockedCounter(t *testing.T) {
	for n := 1; n <= 3; n++ {
		res := tla.Check(t, counter(n, true))
		t.Logf("n=%d: %d states, %d transitions, depth %d, %v", n, res.States, res.Transitions, res.Depth, res.Elapsed)
	}
}
