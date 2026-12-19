package tla

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The cross-check is only worth something if it fails when the engines
// really differ. Break the TLA+ semantics on purpose and require a
// disagreement to be reported.
func TestCrossCheckDetectsDifferentSemantics(t *testing.T) {
	if _, err := exec.LookPath("java"); err != nil {
		t.Skip("java not found")
	}
	if os.Getenv("GOTLA_TLA2TOOLS") == "" && os.Getenv("GOTLA_TLC_DOWNLOAD") != "1" {
		t.Skip("set GOTLA_TLA2TOOLS or GOTLA_TLC_DOWNLOAD=1 to run TLC tests")
	}
	model := func() {
		mu := NewMutex("mu")
		n := NewVar("n", 0)
		var wg WaitGroup
		for i := 0; i < 2; i++ {
			wg.Go(func() {
				mu.Lock()
				n.Store(n.Load() + 1)
				mu.Unlock()
			})
		}
		wg.Wait()
	}
	mutations := map[string][2]string{
		"a mutex that never blocks":         {`[] a.k = "lock" -> ~mutexes[a.o]`, `[] a.k = "lock" -> TRUE`},
		"a store that is lost":              {`[] a.k = "store" -> SetV(p, i, "-", [vars EXCEPT ![a.o] = a.v])`, `[] a.k = "store" -> Same(p, i, "-")`},
		"a WaitGroup that never lets go":    {`[] a.k = "wgwait" -> wgs[a.o] = 0`, `[] a.k = "wgwait" -> FALSE`},
		"an unlock that leaves it locked":   {`THEN SetM(p, i, "-", [mutexes EXCEPT ![a.o] = FALSE])`, `THEN Same(p, i, "-")`},
		"a WaitGroup that miscounts by one": {`LET n == wgs[a.o] + a.d IN`, `LET n == wgs[a.o] + a.d + 1 IN`},
	}
	defer func() { mutateSpec = nil }()
	for name, m := range mutations {
		t.Run(name, func(t *testing.T) {
			mutateSpec = func(src string) string {
				if !strings.Contains(src, m[0]) {
					t.Fatalf("mutation target not found in the spec: %s", m[0])
				}
				return strings.Replace(src, m[0], m[1], 1)
			}
			res := Run(model, CrossCheck())
			if res.Err == nil || !strings.Contains(res.Err.Error(), "disagree") {
				t.Fatalf("the engines were made to differ, but the cross-check reported: err=%v violation=%v", res.Err, res.Violation)
			}
			t.Logf("detected: %v", res.Err)
		})
	}
	mutateSpec = nil
	if res := Run(model, CrossCheck()); !res.OK() {
		t.Fatalf("unmutated model: %+v", res)
	}
}
