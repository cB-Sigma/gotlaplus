package kubernetes82239

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func TestBugIsFound(t *testing.T) {
	res := tla.Run(Model(false))
	if res.Violation == nil || res.Violation.Kind != tla.InvariantViolated {
		t.Fatalf("expected a data race on the volume's annotations, got %+v", res)
	}
	t.Logf("found, as expected (%d states):\n%s", res.States, res.Violation.Format(res))
}

func TestFixPasses(t *testing.T) {
	res := tla.Check(t, Model(true))
	t.Logf("%d states, %v", res.States, res.Elapsed)
}
