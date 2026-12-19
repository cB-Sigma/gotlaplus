# gotlaplus

[![CI](https://github.com/cB-Sigma/gotlaplus/actions/workflows/ci.yml/badge.svg)](https://github.com/cB-Sigma/gotlaplus/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/cB-Sigma/gotlaplus/tla.svg)](https://pkg.go.dev/github.com/cB-Sigma/gotlaplus/tla)

Model check Go code. gotlaplus runs your test in every order it could happen,
and shows you the steps that break it.

1. Write a small Go test for the piece you're not sure about.
2. `go test` runs it in every order the goroutines and inputs allow.
3. If one order breaks it, you get that order, step by step.

It is a library with no dependencies. There is nothing else to install.

```sh
go get github.com/cB-Sigma/gotlaplus
```

Docs: **https://cb-sigma.github.io/gotlaplus/**

## Why a small test, and not my whole program?

You don't point gotlaplus at a whole program. You write a short test of the
one piece you're worried about: two goroutines and the queue between them, or
a cache and the three methods that change it.

To try every order, gotlaplus has to decide which goroutine moves next, so
the test uses `tla.Mutex`, `tla.NewChan` and `tla.Go` where your code uses
`sync.Mutex`, `make(chan)` and `go`. It runs the test again from the start for
each order, and you can't do that with a real database write or network call.
And the number of orders grows so fast that a whole program would never
finish, while a small piece takes milliseconds.

It isn't only for goroutines. [`examples/ringbuffer`](examples/ringbuffer) has
none: gotlaplus picks which method to call next and with what argument, tries
every sequence of calls, and finds the one where `Len` comes out wrong.

## An example

Two goroutines increment a counter, and nobody holds a lock.

```go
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

A normal test of this code passes almost every time. Under gotlaplus it fails
every time, with the reason:

```
--- FAIL: TestCounter (0.00s)
    counter_test.go:10: tla: assertion failed: lost update: count is 1 after 2 increments (counter_test.go:23)
        shortest schedule: 10 steps (38 states explored in 1.4ms)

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

Both goroutines read 0 (steps 3 and 4) before either writes. Wrap the two
lines in a `tla.Mutex` and the test passes, after visiting all 42 states the
model can reach.

## Why

I like what TLA+ does and I don't like maintaining a spec in a second language
next to the code. Most of the concurrency designs I want to check are a few
goroutines, a couple of channels and a lock, and Go is already a fine notation
for that. So the idea here is to keep TLA+'s method (enumerate every reachable
state, check a property in each one, show the shortest path to a bad one) and
let the model be Go.

## What you get

**Drop-in primitives.** `tla.Mutex`, `tla.RWMutex`, `tla.WaitGroup`,
`tla.Once`, `tla.Cond`, `tla.NewChan`, `tla.Select` and `tla.Go` behave like
the ones you know. `tla.Var` is a shared variable, and `tla.Choose(a, b, c)`
is a decision the outside world makes, where every option gets explored.

**Four kinds of failure.** Invariants (`tla.Invariant`, checked in every
state), assertions (`tla.Assert`), deadlocks and leaked goroutines (always
checked), and panics such as a send on a closed channel.

**The shortest counterexample.** The search is breadth-first, so a trace
contains no detours. Each step shows the goroutine, the operation, the source
line and what changed.

**Replay.** Every failure prints a token. Set `GOTLA_REPLAY` to it, or pass it
to `tla.Replay`, and that exact schedule runs again. It's real Go on real
goroutines, so a debugger works.

**A second opinion from TLC.** `tla.CrossCheck()` exports the model to TLA+,
runs TLC on it and fails if the two engines disagree. This needs Java; nothing
else here does. [More below](#tlc).

**Refusals instead of guesses.** A `go` statement in a model, goroutines
sharing a plain variable behind the checker's back, a search that ran out of
budget: each of these stops with an error that says what to change. None of
them can turn into a pass.

## Examples

Each directory under [`examples/`](examples) has a broken variant and a fixed
one, with tests that hold both to their expected result.

| Example | The bug | Found after |
| --- | --- | --- |
| [`ringbuffer`](examples/ringbuffer) | no goroutines: a fixed-size queue whose `Len` is wrong after it wraps | 7 steps |
| [`lostupdate`](examples/lostupdate) | unsynchronised read-modify-write | 10 steps |
| [`boundedqueue`](examples/boundedqueue) | a blocking queue that calls `Signal` where it needs `Broadcast` | 34 steps |
| [`philosophers`](examples/philosophers) | dining philosophers, everyone takes the left fork first | 6 steps |
| [`twophase`](examples/twophase) | two-phase commit where a participant times out and aborts alone | 16 steps |

## Real bugs

The examples above are textbook problems, so I also tried the checker on bugs that real projects shipped and later fixed. [`examples/realbugs`](examples/realbugs) has 176 of them, from Kubernetes (45), Docker (38), CockroachDB (28), etcd (28), gRPC (18), Istio, Knative Serving, Hugo, Syncthing and BoltDB. Each one is a small model with a `fixed` switch and two tests: the checker has to find the bug in the model of the old code, and the model with the upstream fix applied has to pass an exhaustive check. All 176 pairs hold and run in CI.

To be clear about what that means:

- These are known bugs. gotlaplus didn't discover any of them. The lists come from two studies, [Tu et al., ASPLOS 2019](https://songlh.github.io/paper/go-study.pdf) and GoBench (Yuan et al., CGO 2021).
- The models are simplified by hand from the fix commits. They keep the goroutines, locks and channels the bug depends on and drop the rest.
- Some of the bugs are in the projects' tests, not in shipped code.

What it does show is that when a bug like these is in a design you've written down as a model, the checker finds it, usually in a handful of steps (6 on average, 25 at most), and stays quiet on the repaired version. The [full list](https://cb-sigma.github.io/gotlaplus/bugs/) links every model to its upstream issue or commit.

## <a name="tlc"></a>Checking with TLC

```go
tla.Check(t, model, tla.WithTLC())    // TLC gives the verdict
tla.Check(t, model, tla.CrossCheck()) // both engines must agree
```

or `GOTLA_BACKEND=both go test ./...` to do it for a whole run. Point
`GOTLA_TLA2TOOLS` at your `tla2tools.jar`, or set `GOTLA_TLC_DOWNLOAD=1` to
have the 1.7.4 release fetched and checksum-verified. A counterexample from
TLC comes back as the same Go trace, with a token that replays natively.

Be aware of what this does and doesn't establish. A Go closure can't be
translated to TLA+ in general, so the exported module holds two things: tables
recording what each goroutine does next after each sequence of results it can
observe, and hand-written TLA+ definitions of the primitives. TLC works out
the interleavings, the enabled operations, deadlock and the state space from
those definitions on its own. It does not re-derive what your goroutine bodies
compute. The result is a faithful spec but a table-driven one, not something
you'd write by hand.

CI runs [36 models](conformance) through both engines and requires the same
verdict, the same shortest-counterexample length and the same number of
distinct states. Another test breaks the TLA+ semantics on purpose in five
ways and requires each to be caught.

## Limits

A pass means that no reachable state of *the model you wrote, at the size you
wrote it,* breaks a property. It says nothing about code the model leaves out.

- It checks that nothing bad happens. It doesn't yet check that something
  good eventually does, apart from noticing a deadlock.
- State spaces grow quickly, and there's no partial-order reduction yet. Three
  or four goroutines with a handful of steps each finish in well under a
  second. Larger models can take minutes.
- `context`, timers and `sync/atomic` types aren't modelled. A timeout is a
  `tla.Choose` or a `Default` case; an atomic is a `tla.Var`.
- One check runs at a time per process.
- The project is young. The engine is tested against TLC, but it has no
  formal proof and not much mileage. If it ever gives you a wrong answer, I'd
  very much like to see the model.

The docs have [the long version](https://cb-sigma.github.io/gotlaplus/limits/).

## How it works, briefly

Every model goroutine is a real goroutine, run as a coroutine so only one
moves at a time. A `tla` operation doesn't execute straight away: the
goroutine announces what it wants to do and parks. With everyone parked, the
scheduler knows which operations are possible, picks one, applies it, and lets
that goroutine continue to its next operation.

Schedules are explored breadth-first by re-running the model. A state is the
contents of every `tla` object plus a hash of what each goroutine has observed
so far, and a state that has been seen before isn't expanded again.
[DESIGN.md](DESIGN.md) has the details and the alternatives I considered.

## Roadmap

- Checking that something eventually happens (liveness), not only that nothing bad does.
- Partial-order reduction, and a parallel search.
- A translator that produces idiomatic TLA+ for a subset of Go.
- A `go vet` analyzer for the modelling rules.

## Credits

None of the ideas are new. Intercepting synchronisation to control the
scheduler comes from CHESS. Replacing the standard primitives with checkable
ones is what [Loom](https://github.com/tokio-rs/loom) does for Rust.
Breadth-first search over fingerprinted states is how TLC and
[Stateright](https://github.com/stateright/stateright) work.
[TLA-ts](https://github.com/aidenybai/tla-ts) did this for TypeScript and is
the reason I started.

## License

MIT
