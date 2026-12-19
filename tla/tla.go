// Package tla is a model checker for concurrent Go.
//
// A model is an ordinary Go function that uses the drop-in equivalents in
// this package instead of goroutines, channels and sync primitives. Check
// runs it under a scheduler that tries every interleaving, checks the
// invariants you registered in every reachable state, detects deadlocks, and
// reports the shortest schedule that breaks a property as a step-by-step
// trace you can replay.
//
//	func TestCounter(t *testing.T) {
//		tla.Check(t, func() {
//			count := tla.NewVar("count", 0)
//			var wg tla.WaitGroup
//			for i := 0; i < 2; i++ {
//				wg.Go(func() { count.Store(count.Load() + 1) })
//			}
//			wg.Wait()
//			tla.Assert(count.Load() == 2, "lost update")
//		})
//	}
//
// # Rules for models
//
// All state shared between goroutines must live in this package's types (Var,
// Chan, Mutex, ...); a plain variable written by one goroutine and read by
// another is invisible to the scheduler. Model code must be deterministic
// apart from Choose. Goroutines are started with Go, never the go statement.
// Searches are exhaustive only within the bounds you set, and a search that
// hits a bound is reported as incomplete, never as a pass.
package tla

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// ViolationKind says what went wrong.
type ViolationKind int

const (
	// InvariantViolated: a function registered with Invariant returned false.
	InvariantViolated ViolationKind = iota + 1
	// AssertionFailed: an Assert was reached with a false condition.
	AssertionFailed
	// Deadlock: some goroutine has not finished and nothing can run.
	Deadlock
	// Panic: a model goroutine panicked (including send on a closed channel,
	// unlock of an unlocked mutex, and similar misuse).
	Panic

	modelFault ViolationKind = -1
)

func (k ViolationKind) String() string {
	switch k {
	case InvariantViolated:
		return "invariant violated"
	case AssertionFailed:
		return "assertion failed"
	case Deadlock:
		return "deadlock"
	case Panic:
		return "panic"
	}
	return "unknown"
}

// VarState is the value of one piece of model state at a step of a trace.
type VarState struct {
	Name  string
	Value string
}

// Step is one transition of a counterexample. Step 0 is the initial state.
type Step struct {
	Index     int
	Goroutine string
	Op        string
	Location  string // file:line of the operation in the model
	State     []VarState
}

// Violation describes a property that does not hold, with the shortest
// schedule that reaches it.
type Violation struct {
	Kind     ViolationKind
	Name     string   // the invariant's name, for InvariantViolated
	Message  string   // the assertion or panic message
	Location string   // where the assertion was, if known
	Stack    string   // the goroutine's stack, for Panic
	Blocked  []string // what each goroutine was waiting for, for Deadlock
	Trace    []Step
	Replay   string // pass to Replay, or set GOTLA_REPLAY, to rerun this schedule
}

// Result is the outcome of a check.
type Result struct {
	// States is the number of distinct states visited and Transitions the
	// number of model executions it took to find them.
	States      int
	Transitions int
	// Depth is the length of the longest schedule explored.
	Depth int
	// Complete is true when every reachable state was visited. It is false
	// when a violation stopped the search or a bound was hit; Truncated then
	// says which bound.
	Complete  bool
	Truncated string
	Violation *Violation
	// Err reports a problem with the model itself (nondeterminism, a value
	// that cannot be fingerprinted, a goroutine outside the checker's
	// control). No verdict is given when Err is set.
	Err     error
	Elapsed time.Duration
	// Backend is the engine that produced the verdict: "native", "tlc", or
	// "native+tlc" for a cross-check. TLC is set when TLC ran.
	Backend string
	TLC     *TLCRun
}

// OK reports whether the search was exhaustive and found nothing.
func (r *Result) OK() bool { return r.Err == nil && r.Violation == nil && r.Complete }

type config struct {
	maxStates      int
	maxDepth       int
	ignoreDeadlock bool
	watchdog       time.Duration
	backend        backend
	jar            string
	tlcTimeout     time.Duration
	exportDir      string
	specName       string

	testName  string
	behaviour map[behaviourKey]digest // what each goroutine did after each history
	rec       *recorder               // set when the model is being exported to TLA+
	dead      atomic.Bool             // the watchdog abandoned this search
	baseline  int                     // goroutines in the process when the check began
	strayed   chan *failure           // a goroutine outside the check called into it
	execs     int                     // executions so far in this check
	progress  atomic.Int64            // bumped before every goroutine switch
	running   atomic.Pointer[proc]    // who was switched to last, for the watchdog
}

// supervise runs the search on its own goroutine and watches it. A model
// goroutine that blocks on something the scheduler cannot see would hang the
// search forever; the watchdog turns that into an error instead.
func (c *config) supervise(search func(res *Result)) *Result {
	if err := poisoned.Load(); err != nil {
		return &Result{Err: err}
	}
	start := time.Now()
	res := &Result{}
	done := make(chan bool, 1)
	go func() {
		finished := false
		defer func() { done <- finished }()
		guard(res, func() { search(res) })
		finished = true
	}()
	tick := time.NewTicker(c.watchdog / 4)
	defer tick.Stop()
	last, idle := c.progress.Load(), 0
	for {
		select {
		case finished := <-done:
			if !finished {
				res = &Result{Err: modelErrorf("a model goroutine ended the search by calling runtime.Goexit (t.Fatal and t.FailNow do this); use tla.Assert inside models")}
			}
			res.Elapsed = time.Since(start)
			return res
		case f := <-c.strayed:
			// Usually the scheduler notices too and ends the search itself. If
			// it is stuck waiting on that goroutine, do not wait for the watchdog.
			select {
			case <-done:
				res.Complete, res.Err = false, &modelError{msg: f.msg}
			case <-time.After(250 * time.Millisecond):
				c.dead.Store(true)
				poisoned.Store(errPoisoned)
				res = &Result{Err: &modelError{msg: f.msg}}
			}
			res.Elapsed = time.Since(start)
			return res
		case <-tick.C:
			now := c.progress.Load()
			if now != last {
				last, idle = now, 0
				continue
			}
			if idle++; idle < 4 {
				continue
			}
			who, where := "a goroutine", ""
			if p := c.running.Load(); p != nil {
				who = "goroutine " + p.name
				if o := p.last.Load(); o != nil && o.at[0] != 0 {
					where = " (its last operation was at " + o.at.location() + ")"
				}
			}
			c.dead.Store(true)
			poisoned.Store(errPoisoned)
			return &Result{Elapsed: time.Since(start), Err: modelErrorf("%s did not reach a tla operation within %v%s. It is probably blocked on a real channel, sync primitive or sleep, or looping without any tla operation; model code must use the tla equivalents. The stuck goroutines have been abandoned", who, c.watchdog, where)}
		}
	}
}

var errPoisoned = modelErrorf("an earlier check in this process abandoned goroutines that were blocked outside the checker's control, so no further checks can run safely; fix that model first")

// Option configures a check.
type Option func(*config)

// MaxStates bounds the number of distinct states explored (default 1,000,000).
// A search that hits the bound is incomplete and Check fails.
func MaxStates(n int) Option { return func(c *config) { c.maxStates = n } }

// MaxDepth bounds the length of schedules explored (default 10,000 steps).
// A search that hits the bound is incomplete and Check fails.
func MaxDepth(n int) Option { return func(c *config) { c.maxDepth = n } }

// IgnoreDeadlock turns off deadlock detection, for models whose goroutines
// are meant to block forever (a server loop waiting on a channel).
func IgnoreDeadlock() Option { return func(c *config) { c.ignoreDeadlock = true } }

// Watchdog sets how long a goroutine may run without reaching a tla
// operation before the checker gives up on it (default 10s). A goroutine that
// blocks on a real channel or mutex never reaches one.
func Watchdog(d time.Duration) Option { return func(c *config) { c.watchdog = d } }

func newConfig(opts []Option) *config {
	c := &config{maxStates: 1_000_000, maxDepth: 10_000, watchdog: 10 * time.Second, tlcTimeout: 10 * time.Minute, strayed: make(chan *failure, 1)}
	for _, o := range opts {
		o(c)
	}
	switch strings.ToLower(os.Getenv("GOTLA_BACKEND")) {
	case "native":
		c.backend = backendNative
	case "tlc":
		c.backend = backendTLC
	case "both":
		c.backend = backendBoth
	}
	return c
}

// poisoned is set once a search has been abandoned with goroutines still
// alive: they could wake at any time and corrupt a later check.
var poisoned atomic.Pointer[modelError]

// TB is the part of testing.TB that Check uses.
type TB interface {
	Helper()
	Errorf(format string, args ...any)
	Logf(format string, args ...any)
}

// Run explores every interleaving of model and returns what it found. Use it
// when a violation is the expected outcome; use Check in ordinary tests.
func Run(model func(), opts ...Option) *Result {
	c := newConfig(opts)
	if c.backend != backendNative {
		return c.viaTLC(model)
	}
	res := c.explore(model)
	res.Backend = "native"
	return res
}

// Check explores every interleaving of model and fails the test if a
// property is violated, the model is faulty, or the search was cut short by a
// bound. If the GOTLA_REPLAY environment variable holds a replay token, only
// that schedule is run.
func Check(t TB, model func(), opts ...Option) *Result {
	t.Helper()
	if token := os.Getenv("GOTLA_REPLAY"); token != "" {
		return Replay(t, token, model, opts...)
	}
	if n, ok := t.(interface{ Name() string }); ok && n.Name() != "" {
		// Name the TLA+ module after the test unless the caller chose a name.
		opts = append([]Option{SpecName(n.Name())}, opts...)
	}
	res := Run(model, opts...)
	report(t, res)
	return res
}

func testName(t TB) string {
	if n, ok := t.(interface{ Name() string }); ok && n.Name() != "" {
		return "'^" + strings.ReplaceAll(n.Name(), "/", "$/^") + "$'"
	}
	return "<this test>"
}

// Replay runs the single schedule named by a replay token and fails the test
// if it still breaks a property. Pin a counterexample with it to turn a found
// bug into a deterministic regression test.
func Replay(t TB, token string, model func(), opts ...Option) *Result {
	t.Helper()
	res := RunReplay(token, model, opts...)
	report(t, res)
	return res
}

// RunReplay is Replay without a testing.TB.
func RunReplay(token string, model func(), opts ...Option) *Result {
	c := newConfig(opts)
	idx, err := parseToken(token)
	if err != nil {
		return &Result{Err: err}
	}
	prefix := make([]pick, len(idx))
	for i, n := range idx {
		prefix[i] = pick{idx: n}
	}
	return c.replay(model, prefix)
}

func report(t TB, res *Result) {
	t.Helper()
	switch {
	case res.Err != nil:
		t.Errorf("tla: cannot check this model: %v", res.Err)
	case res.Violation != nil:
		t.Errorf("%s", res.Violation.format(res, testName(t)))
	case !res.Complete:
		t.Errorf("tla: search incomplete: %s after %d states (depth %d). Nothing was found, but not every state was explored; shrink the model or raise the bound.",
			res.Truncated, res.States, res.Depth)
	}
}

const tokenPrefix = "v1:"

func formatToken(indices []int32) string {
	parts := make([]string, len(indices))
	for i, n := range indices {
		parts[i] = strconv.Itoa(int(n))
	}
	return tokenPrefix + strings.Join(parts, ".")
}

func parseToken(token string) ([]int32, error) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(token), tokenPrefix)
	if !ok {
		return nil, fmt.Errorf("replay token %q does not start with %q", token, tokenPrefix)
	}
	if rest == "" {
		return nil, nil
	}
	var out []int32
	for _, part := range strings.Split(rest, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("replay token %q is malformed at %q", token, part)
		}
		out = append(out, int32(n))
	}
	return out, nil
}
