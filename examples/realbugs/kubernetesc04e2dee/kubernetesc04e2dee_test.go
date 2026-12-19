package kubernetesc04e2dee

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func TestBugIsFound(t *testing.T) {
	res := tla.Run(Model(false))
	if res.Violation == nil || res.Violation.Kind != tla.Deadlock {
		t.Fatalf("expected the second GetZone call to hang on the mutex the first one kept, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}

func TestFixPasses(t *testing.T) {
	res := tla.Check(t, Model(true))
	t.Logf("%d states, %v", res.States, res.Elapsed)
}
