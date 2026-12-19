# gotlaplus

**A model checker for Go, in the spirit of TLA+.** Write a small concurrent
model as ordinary-looking Go. gotlaplus runs it under a scheduler that tries
every interleaving, checks your invariants in every reachable state, and when
something breaks it hands you the shortest failing schedule as a step-by-step
trace you can replay. It runs inside `go test` and needs nothing but Go.

```sh
go get github.com/cB-Sigma/gotlaplus
```

Requires Go 1.23 or later. No Java, no TLC, no separate tool to install
(TLC is available as an optional second engine, see below).

## A bug in ten lines

Two goroutines increment a counter. The read and the write are separate
steps, so one increment can be lost.

```go
package counter

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func TestCounter(t *testing.T) {
	tla.Check(t, func() {
		count := tla.NewVar("count", 0)
		var wg tla.WaitGroup

		for i := 0; i < 2; i++ {
			wg.Go(func() {
				v := count.Load()
				count.Store(v + 1)
			})
		}

		wg.Wait()
		got := count.Load()
		tla.Assert(got == 2, "lost update: count is %d after 2 increments", got)
	})
}
```

`go test` fails with the shortest schedule that loses the update:

```
--- FAIL: TestCounter (0.00s)
    counter_test.go:10: tla: assertion failed: lost update: count is 1 after 2 increments (counter_test.go:23)
        shortest schedule: 10 steps (38 states explored in 2.4ms)

                    initial state
                count = 0, waitgroup#1 = 0
           1  main  waitgroup#1.Add(1) = 1      counter_test.go:15
                waitgroup#1 = 1
           2  main  waitgroup#1.Add(1) = 2      counter_test.go:15
                waitgroup#1 = 2
           3  g1    load count = 0              counter_test.go:16
           4  g2    load count = 0              counter_test.go:16
           5  g1    store count = 1             counter_test.go:17
                count = 1
           6  g1    waitgroup#1.Done() = 1
                waitgroup#1 = 1
           7  g2    store count = 1             counter_test.go:17
           8  g2    waitgroup#1.Done() = 0
                waitgroup#1 = 0
           9  main  waitgroup#1.Wait() returns  counter_test.go:21
          10  main  load count = 1              counter_test.go:22

        replay this schedule:  GOTLA_REPLAY=v1:0.0.0.1.0.0.0.0.0.0 go test -run '^TestCounter$'
        or pin it in a test:   tla.Replay(t, "v1:0.0.0.1.0.0.0.0.0.0", model)
```

Each row is one step: which goroutine moved, what it did, where in your
source, and which state changed. Put a `tla.Mutex` around the two lines and
the same test passes, having visited every reachable state.

## What you write

Models use drop-in equivalents of Go's concurrency primitives. The scheduler
can only interleave what it can see, so shared state goes through them.

| Go | gotlaplus |
| --- | --- |
| `go f()` | `tla.Go(f)`, `tla.GoNamed(name, f)` |
| `make(chan T, n)`, `ch <- v`, `<-ch`, `close(ch)`, `range ch` | `tla.NewChan[T](name, n)`, `Send`, `Recv`, `Close`, `All` |
| `select` | `tla.Select(ch.OnRecv(fn), ch2.OnSend(v, fn), tla.Default(fn))` |
| `sync.Mutex`, `sync.RWMutex` | `tla.Mutex`, `tla.RWMutex` (zero value usable) |
| `sync.WaitGroup`, `sync.Once`, `sync.Cond` | `tla.WaitGroup`, `tla.Once`, `tla.Cond` |
| a shared variable, `atomic.*` | `tla.Var[T]`: `Load`, `Store`, `Update`, `CompareAndSwap` |
| the environment deciding something | `tla.Choose(options...)` explores every option |

And the properties:

| | |
| --- | --- |
| `tla.Invariant(name, fn)` | must hold in every reachable state |
| `tla.Assert(cond, msg)` | must hold when this line is reached |
| deadlock | reported whenever some goroutine is unfinished and nothing can run; `tla.IgnoreDeadlock()` turns it off |
| panics | send on a closed channel, unlock of an unlocked mutex, a negative WaitGroup counter and any panic in your model are violations with a trace |

`tla.Check(t, model)` fails the test on a violation. `tla.Run(model)` returns
the result instead, for tests where a violation is what you expect.

## Replaying a counterexample

Every violation comes with a replay token. The schedule is deterministic, so
you can rerun exactly that interleaving:

```sh
GOTLA_REPLAY=v1:0.0.0.1.0.0.0.0.0.0 go test -run '^TestCounter$'
```

or pin it as a regression test that fails for as long as the bug is there:

```go
func TestLostUpdateRegression(t *testing.T) {
	tla.Replay(t, "v1:0.0.0.1.0.0.0.0.0.0", model)
}
```

Because the model is real Go running on real goroutines, you can set a
breakpoint in it and step through the failing schedule in a debugger.

## Examples

Each example is a package with a buggy and a fixed variant, run by
`go test ./examples/...`.

| Example | What it shows | Result |
| --- | --- | --- |
| [`lostupdate`](examples/lostupdate) | unsynchronised read-modify-write | assertion fails after 10 steps |
| [`boundedqueue`](examples/boundedqueue) | a blocking queue that wakes waiters with `Signal` on one shared `Cond` | deadlock after 34 steps; `Broadcast` passes |
| [`philosophers`](examples/philosophers) | dining philosophers | deadlock after 6 steps; ordered forks pass |
| [`twophase`](examples/twophase) | two-phase commit over channels, with a participant that times out and aborts on its own | atomicity invariant fails after 16 steps; the patient protocol passes |

Measured on one machine (Intel Xeon 2.1 GHz, Go 1.24), single run each, to
give a sense of scale rather than as a benchmark:

| Model | Distinct states | Time |
| --- | --- | --- |
| lost update, 2 goroutines (bug found) | 38 | 4 ms |
| two-phase commit, 2 participants (passes) | 264 | 23 ms |
| dining philosophers, 3, ordered forks (passes) | 391 | 39 ms |
| bounded queue, 1 producer, 2 consumers, `Signal` (deadlock found) | 1,257 | 105 ms |
| bounded queue, 1 producer, 2 consumers, `Broadcast` (passes) | 1,871 | 149 ms |

## Checking with TLC

The native engine is the default. If you want a second opinion from TLC, the
model checker that has been checking TLA+ specifications since 1999, it is
one switch:

```go
tla.Check(t, model, tla.WithTLC())    // verdict comes from TLC
tla.Check(t, model, tla.CrossCheck()) // run both, fail if they disagree
```

or, without touching the tests:

```sh
GOTLA_BACKEND=both go test ./...
```

This mode needs Java and `tla2tools.jar`. Point `GOTLA_TLA2TOOLS` at a jar you
have, or set `GOTLA_TLC_DOWNLOAD=1` to fetch the pinned TLA+ tools 1.8.0
release (checksum-verified) into your cache directory. Nothing is downloaded
unless you ask.

A counterexample found by TLC is mapped back to Go and printed in exactly the
same format as a native one, with a replay token that runs it natively.
`tla.ExportTo(dir)` keeps the generated `.tla` and `.cfg`; `tla.Export`
returns them without running TLC.

**What TLC checks, precisely.** A running Go closure cannot be turned into
TLA+ text, so gotlaplus does this instead: it runs the model natively and
records, for each goroutine, which operation it performs next after every
sequence of results it can observe. The generated module contains those
recordings as tables, plus hand-written TLA+ definitions of what each
primitive does (channels, mutexes, select, wait groups, condition variables
and so on). TLC then explores the interleavings from those definitions on its
own.

So TLC independently re-derives the things a model checker can get wrong:
which operations are enabled, every interleaving, the meaning of each
primitive, deadlock, and the reachable state space. If it ever reaches a point
the native engine did not record, the check fails as a disagreement. What TLC
does not re-derive is the behaviour of your goroutine bodies and the truth of
your invariants on a given state: those are Go code, they are executed, and
their results are recorded. The generated module is therefore a faithful but
table-driven spec, not an idiomatic hand-written one.

The [conformance suite](conformance) runs 36 models (the examples and one or
more models per primitive) under both engines in CI and requires the same
verdict, the same shortest-counterexample length, and for passing models the
same number of distinct states. A companion test breaks the TLA+ semantics in
five ways and requires each to be reported as a disagreement.

## How it works

Each model goroutine is a real goroutine, but only one runs at a time. Every
`tla` operation is a scheduling point: the goroutine announces what it wants
to do and parks. With every goroutine parked the scheduler knows exactly which
operations can proceed, checks the invariants, picks one, applies it and lets
that goroutine run to its next operation.

The search is breadth-first over schedules, which is why the counterexample
you get is the shortest one. A state is the value of every `tla` object plus a
hash of what each goroutine has observed so far; schedules that reach a state
already seen are not explored again. [DESIGN.md](DESIGN.md) has the details.

## What a pass means, and what it does not

A passing check means: for this model, with these bounds, no reachable state
breaks an invariant or assertion, and none is a deadlock. It is a statement
about the model you wrote, not about your production code.

Things to know:

- **Shared state must go through `tla` types.** A plain variable written by
  one goroutine and read by another is invisible to the scheduler, and races
  on it are not explored. This rule is not yet checked for you.
- **Models must be deterministic** apart from `tla.Choose`: no dependence on
  map iteration order, time or randomness. The checker verifies that
  re-running a schedule reaches the same state and stops with an error if not.
- **Goroutines are started with `tla.Go`.** A `go` statement, or blocking on a
  real channel or mutex, is reported as an error rather than checked wrongly.
- **Bounds are never silent.** A search that hits `tla.MaxDepth` or
  `tla.MaxStates` fails the test as incomplete. A goroutine that loops forever
  makes the state space infinite; bound the loop.
- **State space grows fast.** The search re-executes the model for every
  transition and has no partial-order reduction yet. Models with three or four
  goroutines doing a handful of steps each check in well under a second;
  larger ones can take minutes. Keep models small.
- **Safety only, for now.** Invariants, assertions and deadlock are checked.
  Liveness ("eventually", "leads to", fairness) is not implemented.
- **TLC mode has two extra requirements.** The native search must complete
  within its bounds, and objects must be created in an order that does not
  depend on the schedule; in practice, create them with their constructors
  (`tla.NewMutex`, ...) before starting goroutines. A model that breaks either
  rule still checks natively and is refused for TLC with an explanation.
- **One check at a time per process.** Tests using `t.Parallel` still work but
  their checks run one after another.
- **Not covered yet:** `context`, timers and `time.After` (model a timeout
  with `tla.Choose` or a `Default` case), nil channels, `sync/atomic` types
  (use `tla.Var`), `sync.Pool`, `sync.Map`.

## Roadmap

- Liveness and fairness ("eventually", "leads to"), natively and through TLC.
- A source-level translator that emits idiomatic TLA+ for a subset of Go, in
  addition to today's table-driven export.
- Partial-order reduction and parallel search.
- A `vet`-style analyzer for the modelling rules.

## Related work

gotlaplus borrows from a long line of tools. The drop-in-primitives approach
is [Loom](https://github.com/tokio-rs/loom)'s; the scheduler that sees each
goroutine's pending operation follows CHESS; breadth-first search over hashed
states is what TLC and [Stateright](https://github.com/stateright/stateright)
do. In Go, [detest](https://github.com/k1LoW/detest) explores schedules of
production code at its database and HTTP boundaries, and
[diexodos](https://github.com/haru0017/diexodos) checks explicit state
machines with liveness. [TLA-ts](https://github.com/aidenybai/tla-ts) does for
TypeScript what this project aims to do for Go, and was the prompt for it.

## License

MIT. See [LICENSE](LICENSE).
