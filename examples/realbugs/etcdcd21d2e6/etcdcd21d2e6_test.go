package etcdcd21d2e6

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func TestBugIsFound(t *testing.T) {
	res := tla.Run(Model(false))
	if res.Violation == nil || res.Violation.Kind != tla.Deadlock {
		t.Fatalf("expected the deadlock between Close and the reconnecting watcher to be reported, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}

func TestFixPasses(t *testing.T) {
	res := tla.Check(t, Model(true))
	t.Logf("%d states, %v", res.States, res.Elapsed)
}
