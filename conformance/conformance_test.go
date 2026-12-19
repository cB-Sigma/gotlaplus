// Package conformance runs every model under both engines and requires them
// to agree: the same verdict, the same shortest-counterexample length, and,
// for passing models, the same number of distinct states.
//
// The TLC side needs Java and tla2tools.jar. Set GOTLA_TLA2TOOLS to the jar,
// or GOTLA_TLC_DOWNLOAD=1 to fetch the pinned release; without either the
// suite is skipped.
package conformance

import (
	"os"
	"os/exec"
	"testing"

	"github.com/cB-Sigma/gotlaplus/examples/boundedqueue"
	"github.com/cB-Sigma/gotlaplus/examples/lostupdate"
	"github.com/cB-Sigma/gotlaplus/examples/philosophers"
	"github.com/cB-Sigma/gotlaplus/examples/twophase"
	"github.com/cB-Sigma/gotlaplus/tla"
)

type entry struct {
	name  string
	model func()
	opts  []tla.Option
}

var suite = []entry{
	{"lostupdate/locked-2", lostupdate.Counter(2, true), nil},
	{"lostupdate/locked-3", lostupdate.Counter(3, true), nil},
	{"lostupdate/unlocked-2", lostupdate.Counter(2, false), nil},
	{"lostupdate/unlocked-3", lostupdate.Counter(3, false), nil},
	{"philosophers/naive-3", philosophers.Table(3, false), nil},
	{"philosophers/ordered-3", philosophers.Table(3, true), nil},
	{"twophase/patient-2", twophase.Model(2, false), nil},
	{"twophase/impatient-2", twophase.Model(2, true), nil},
	{"boundedqueue/signal-1p2c", boundedqueue.Model(1, 2, 1, 2, false), nil},
	{"boundedqueue/broadcast-1p2c", boundedqueue.Model(1, 2, 1, 2, true), nil},
	{"boundedqueue/signal-1p1c", boundedqueue.Model(1, 1, 1, 2, false), nil},

	{"primitives/unbuffered", unbuffered, nil},
	{"primitives/buffered-close-range", bufferedCloseRange, nil},
	{"primitives/send-on-closed", sendOnClosed, nil},
	{"primitives/close-twice", closeTwice, nil},
	{"primitives/select-both-ready", selectBothReady, nil},
	{"primitives/select-default", selectDefault, nil},
	{"primitives/select-loop-quit", selectLoopQuit, nil},
	{"primitives/select-send-default", selectSendDefault, nil},
	{"primitives/trylock", tryLock, nil},
	{"primitives/unlock-unlocked", unlockUnlocked, nil},
	{"primitives/rwmutex-exclusion", rwExclusion, nil},
	{"primitives/rwmutex-recursive-rlock", rwRecursiveRLock, nil},
	{"primitives/waitgroup-negative", wgNegative, nil},
	{"primitives/once", once, nil},
	{"primitives/cond-broadcast", condBroadcast, nil},
	{"primitives/cas", cas, nil},
	{"primitives/choose", choose, nil},
	{"primitives/invariant", invariant, nil},
	{"primitives/invariant-initial", invariantInitial, nil},
	{"primitives/struct-map-state", structState, nil},
	{"primitives/server-loop-ignore-deadlock", serverLoop, []tla.Option{tla.IgnoreDeadlock()}},
	{"primitives/server-loop-deadlock", serverLoop, nil},
	{"primitives/nested-goroutines", nested, nil},
	{"primitives/var-created-late", lateVar, nil},
	{"primitives/panic-in-child", panicInChild, nil},
}

func TestEnginesAgree(t *testing.T) {
	if _, err := exec.LookPath("java"); err != nil {
		t.Skip("java not found")
	}
	if os.Getenv("GOTLA_TLA2TOOLS") == "" && os.Getenv("GOTLA_TLC_DOWNLOAD") != "1" {
		t.Skip("set GOTLA_TLA2TOOLS or GOTLA_TLC_DOWNLOAD=1 to run the conformance suite")
	}
	for _, e := range suite {
		t.Run(e.name, func(t *testing.T) {
			res := tla.Run(e.model, append([]tla.Option{tla.CrossCheck(), tla.SpecName(e.name)}, e.opts...)...)
			if res.Err != nil {
				out := ""
				if res.TLC != nil {
					out = res.TLC.Output
				}
				t.Fatalf("%v\n%s", res.Err, out)
			}
			if res.Violation != nil {
				t.Logf("both engines: %s, shortest counterexample %d steps", res.Violation.Kind, len(res.Violation.Trace)-1)
			} else {
				t.Logf("both engines: pass, %d distinct states", res.States)
			}
		})
	}
}
