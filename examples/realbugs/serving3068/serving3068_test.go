package serving3068

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func TestBugIsFound(t *testing.T) {
	res := tla.Run(Model(false))
	if res.Violation == nil || res.Violation.Kind != tla.Panic {
		t.Fatalf("expected a send on the closed work channel to be reported as a panic, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}

func TestFixPasses(t *testing.T) {
	res := tla.Check(t, Model(true))
	t.Logf("%d states, %v", res.States, res.Elapsed)
}

// The upstream patch checks the done channel and then sends, so a Go that
// overlaps Wait can pass the check and still reach the closed work channel.
func TestPatchLeavesAWindow(t *testing.T) {
	res := tla.Run(Overlapping())
	if res.Violation == nil || res.Violation.Kind != tla.Panic {
		t.Fatalf("expected the overlapping submit to panic, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}
