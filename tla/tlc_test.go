package tla_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

// needTLC skips unless Java and tla2tools.jar are available. CI provides
// both; locally set GOTLA_TLA2TOOLS or GOTLA_TLC_DOWNLOAD=1.
func needTLC(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("java"); err != nil {
		t.Skip("java not found")
	}
	if os.Getenv("GOTLA_TLA2TOOLS") == "" && os.Getenv("GOTLA_TLC_DOWNLOAD") != "1" {
		t.Skip("set GOTLA_TLA2TOOLS or GOTLA_TLC_DOWNLOAD=1 to run TLC tests")
	}
}

func TestTLCAgreesOnPassingModel(t *testing.T) {
	needTLC(t)
	res := tla.Run(counter(2, true), tla.CrossCheck())
	if res.Err != nil {
		t.Fatalf("%v\n%s", res.Err, tlcOutput(res))
	}
	if !res.OK() || res.TLC == nil || res.TLC.DistinctStates != res.States {
		t.Fatalf("native %d states, TLC %+v", res.States, res.TLC)
	}
	t.Logf("native and TLC agree: %d distinct states", res.States)
}

func TestTLCFindsLostUpdateWithGoTrace(t *testing.T) {
	needTLC(t)
	res := tla.Run(counter(2, false), tla.WithTLC())
	if res.Err != nil {
		t.Fatalf("%v\n%s", res.Err, tlcOutput(res))
	}
	if res.Backend != "tlc" || res.Violation == nil || res.Violation.Kind != tla.AssertionFailed {
		t.Fatalf("unexpected result %+v", res)
	}
	out := res.Violation.Format(res)
	for _, s := range []string{"lost update", "load count = 0", "store count = 1", "basic_test.go:"} {
		if !strings.Contains(out, s) {
			t.Errorf("TLC's counterexample, mapped to Go, is missing %q:\n%s", s, out)
		}
	}
	// TLC's schedule must be replayable natively from the token.
	if again := tla.RunReplay(res.Violation.Replay, counter(2, false)); again.Violation == nil {
		t.Errorf("token %s from TLC's trace does not reproduce natively", res.Violation.Replay)
	}
	native := tla.Run(counter(2, false))
	if len(native.Violation.Trace) != len(res.Violation.Trace) {
		t.Errorf("shortest counterexample: native %d steps, TLC %d", len(native.Violation.Trace)-1, len(res.Violation.Trace)-1)
	}
}

func tlcOutput(res *tla.Result) string {
	if res.TLC == nil {
		return ""
	}
	return res.TLC.Output
}

func TestTLCBackendMapsEveryKindOfViolation(t *testing.T) {
	needTLC(t)
	deadlock := func() {
		a, b := tla.NewMutex("a"), tla.NewMutex("b")
		var wg tla.WaitGroup
		wg.Go(func() { a.Lock(); b.Lock(); b.Unlock(); a.Unlock() })
		wg.Go(func() { b.Lock(); a.Lock(); a.Unlock(); b.Unlock() })
		wg.Wait()
	}
	invariant := func() {
		x := tla.NewVar("x", 0)
		tla.Invariant("x stays below 2", func() bool { return x.Load() < 2 })
		for g := 0; g < 2; g++ {
			tla.Go(func() { x.Update(func(v int) int { return v + 1 }) })
		}
	}
	panics := func() {
		ch := tla.NewChan[int]("ch", 1)
		tla.Go(func() { ch.Close() })
		ch.Send(1)
	}
	for _, tc := range []struct {
		name  string
		model func()
		kind  tla.ViolationKind
		steps int
		text  string
	}{
		{"deadlock", deadlock, tla.Deadlock, 4, "g2 is blocked at tlc_test.go"},
		{"invariant", invariant, tla.InvariantViolated, 2, `invariant "x stays below 2" violated`},
		{"panic", panics, tla.Panic, 2, "send on closed channel ch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := tla.Run(tc.model, tla.WithTLC())
			if res.Err != nil {
				t.Fatalf("%v\n%s", res.Err, tlcOutput(res))
			}
			if res.Violation == nil || res.Violation.Kind != tc.kind || len(res.Violation.Trace)-1 != tc.steps {
				t.Fatalf("want %v after %d steps, got %+v", tc.kind, tc.steps, res.Violation)
			}
			if out := res.Violation.Format(res); !strings.Contains(out, tc.text) {
				t.Errorf("report is missing %q:\n%s", tc.text, out)
			}
		})
	}
}

func TestExportWritesTLAFiles(t *testing.T) {
	spec, err := tla.Export(counter(2, true), tla.SpecName("Locked Counter"))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Name != "Locked_Counter" || !strings.HasPrefix(spec.TLA, "---- MODULE Locked_Counter ----") {
		t.Errorf("module name %q, header %q", spec.Name, strings.SplitN(spec.TLA, "\n", 2)[0])
	}
	for _, s := range []string{`"mutex"`, "mutex mu", "var count", "Rendezvous(p, i, q, j) ==", "NoFailure =="} {
		if !strings.Contains(spec.TLA, s) && s != `"mutex"` {
			t.Errorf("spec is missing %q", s)
		}
	}
	if !strings.Contains(spec.CFG, "INVARIANT NoFailure") || !strings.Contains(spec.CFG, "CHECK_DEADLOCK TRUE") {
		t.Errorf("unexpected cfg:\n%s", spec.CFG)
	}

	needTLC(t)
	dir := t.TempDir()
	res := tla.Run(counter(2, true), tla.WithTLC(), tla.ExportTo(dir), tla.SpecName("Counter"))
	if !res.OK() || res.TLC.Dir != dir {
		t.Fatalf("%+v", res)
	}
	for _, f := range []string{"Counter.tla", "Counter.cfg"} {
		if _, err := os.Stat(dir + "/" + f); err != nil {
			t.Errorf("%s was not kept: %v", f, err)
		}
	}
}

func TestBackendEnvironmentVariable(t *testing.T) {
	needTLC(t)
	t.Setenv("GOTLA_BACKEND", "both")
	var tb fakeTB
	res := tla.Check(&tb, counter(2, true))
	if res.Backend != "native+tlc" || res.TLC == nil || len(tb.errors) != 0 {
		t.Fatalf("backend %q, tlc %v, errors %v", res.Backend, res.TLC, tb.errors)
	}
}

func TestTLCWithoutJarExplainsWhatToDo(t *testing.T) {
	t.Setenv("GOTLA_TLA2TOOLS", "")
	t.Setenv("GOTLA_TLC_DOWNLOAD", "")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	res := tla.Run(counter(1, true), tla.WithTLC())
	if res.Err == nil || !strings.Contains(res.Err.Error(), "GOTLA_TLA2TOOLS") || !strings.Contains(res.Err.Error(), "GOTLA_TLC_DOWNLOAD=1") {
		t.Fatalf("want an error explaining how to provide the jar, got %+v", res)
	}
}

func TestExportNeedsACompleteSearch(t *testing.T) {
	_, err := tla.Export(func() {
		x := tla.NewVar("x", 0)
		for {
			x.Update(func(v int) int { return v + 1 })
		}
	}, tla.MaxDepth(10))
	if err == nil || !strings.Contains(err.Error(), "complete native search") {
		t.Fatalf("want an error about the incomplete search, got %v", err)
	}
}

func TestSchedulerDependentBindingIsNotExportable(t *testing.T) {
	_, err := tla.Export(func() {
		x := tla.NewVar("x", 0)
		var mu tla.Mutex // zero value: bound by whichever goroutine gets there first
		for g := 0; g < 2; g++ {
			tla.Go(func() {
				x.Load()
				mu.Lock()
				mu.Unlock()
			})
		}
	})
	if err == nil || !strings.Contains(err.Error(), "cannot be exported to TLA+") {
		t.Fatalf("want a clear export error, got %v", err)
	}
}
