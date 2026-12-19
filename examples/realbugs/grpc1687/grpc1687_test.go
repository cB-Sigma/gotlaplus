package grpc1687

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func TestBugIsFound(t *testing.T) {
	res := tla.Run(Model(false))
	if res.Violation == nil || res.Violation.Kind != tla.Panic {
		t.Fatalf("expected a send on the closed writes channel to be reported as a panic, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}

func TestFixPasses(t *testing.T) {
	res := tla.Check(t, Model(true))
	t.Logf("%d states, %v", res.States, res.Elapsed)
}
