package boundedqueue

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func TestSignalDeadlocks(t *testing.T) {
	res := tla.Run(Model(1, 2, 1, 2, false))
	if res.Violation == nil || res.Violation.Kind != tla.Deadlock {
		t.Fatalf("expected a deadlock, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}

func TestBroadcastIsCorrect(t *testing.T) {
	res := tla.Check(t, Model(1, 2, 1, 2, true))
	t.Logf("%d states, %d executions, %v", res.States, res.Transitions, res.Elapsed)
}

// With one producer and one consumer Signal cannot wake the wrong side.
func TestSignalIsEnoughForOneProducerOneConsumer(t *testing.T) {
	tla.Check(t, Model(1, 1, 1, 2, false))
}
