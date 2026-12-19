package twophase

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func TestTwoPhaseCommitIsAtomic(t *testing.T) {
	res := tla.Check(t, Model(2, false))
	t.Logf("%d states, %d executions, %v", res.States, res.Transitions, res.Elapsed)
}

func TestImpatientParticipantBreaksAtomicity(t *testing.T) {
	res := tla.Run(Model(2, true))
	if res.Violation == nil || res.Violation.Kind != tla.InvariantViolated {
		t.Fatalf("expected an atomicity violation, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}
