package ringbuffer

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func TestFixedRingMatchesASlice(t *testing.T) {
	tla.Check(t, Model(true, 6))
}

func TestWrongLenIsFound(t *testing.T) {
	res := tla.Run(Model(false, 6))
	if res.Violation == nil {
		t.Fatal("the checker did not find the wrong Len")
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}
