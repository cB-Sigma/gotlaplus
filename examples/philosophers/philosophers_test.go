package philosophers

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func TestNaiveTableDeadlocks(t *testing.T) {
	res := tla.Run(Table(3, false))
	if res.Violation == nil || res.Violation.Kind != tla.Deadlock {
		t.Fatalf("expected a deadlock, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}

func TestOrderedForksNeverDeadlock(t *testing.T) {
	res := tla.Check(t, Table(3, true))
	t.Logf("%d states, %d executions, %v", res.States, res.Transitions, res.Elapsed)
}
