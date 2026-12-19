package lostupdate

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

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
