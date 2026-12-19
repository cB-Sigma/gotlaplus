# gotlaplus design (draft for owner review)

Status: proposal. Nothing here is built yet except a 200-line throwaway spike
that validated the scheduler and the state-hashing idea (numbers below).

## What a user writes

```go
import "github.com/cB-Sigma/gotlaplus/tla"

func TestCounter(t *testing.T) {
	tla.Check(t, func(m *tla.Model) {
		count := tla.NewVar(m, "count", 0)
		var mu tla.Mutex
		var wg tla.WaitGroup

		for i := 0; i < 2; i++ {
			wg.Add(1)
			tla.Go(func() {
				defer wg.Done()
				mu.Lock()
				count.Store(count.Load() + 1)
				mu.Unlock()
			})
		}

		m.Invariant("count never exceeds workers", func() bool { return count.Peek() <= 2 })
		wg.Wait()
		tla.Assert(count.Load() == 2, "lost update")
	})
}
```

Remove the lock and `go test` fails with the shortest schedule that loses an
update, printed step by step (goroutine, operation, source line, variable
values) plus a `GOTLA_REPLAY=...` token. `tla.Replay(t, token, model)` pins
that schedule as a deterministic regression test.

Public surface for milestone 1:

| Go | gotlaplus |
| --- | --- |
| `go f()` | `tla.Go(f)` |
| `make(chan T, n)`, `<-`, `close` | `tla.NewChan[T](n)`, `Send`, `Recv`, `Close` |
| `select` | `tla.Select(ch.OnRecv(fn), ch2.OnSend(v, fn), tla.Default(fn))` |
| `sync.Mutex`, `RWMutex`, `WaitGroup`, `Once` | `tla.Mutex`, `tla.RWMutex`, `tla.WaitGroup`, `tla.Once` (zero value usable) |
| shared variable / `atomic.*` | `tla.Var[T]` (`Load`, `Store`, `CompareAndSwap`; `Peek` inside invariants) |
| nondeterministic input | `tla.Choose(m, values...)` |
| checks | `m.Invariant(name, fn)`, `tla.Assert(cond, msg)`, deadlock detection on by default |
| bounds | `tla.MaxDepth(n)`, `tla.MaxStates(n)` |

## Engine

**Controlled scheduler.** Each model goroutine is a real goroutine, but exactly
one runs at a time. Every `tla` operation is a scheduling point: the goroutine
publishes the operation it wants to perform and parks. When all goroutines are
parked the scheduler knows every pending operation, so it can compute exactly
which are enabled (a send on a full channel is not, a lock on a held mutex is
not, an unbuffered send needs a pending receiver and is one joint step). It
checks invariants in that state, picks one enabled step, applies its effect
atomically and resumes that goroutine until its next operation. No enabled
step while some goroutine is unfinished is a deadlock. `select` contributes
one choice per ready case; `default` only when none is ready, as in Go.

**Search.** Breadth-first over schedule prefixes, re-executing the model from
the start for each prefix (the state lives in Go stacks and cannot be
snapshotted). BFS is what makes the reported counterexample the shortest one.

**State hashing.** A state fingerprint is: the value of every `tla` object
(vars, channel buffers, lock holders, waitgroup counters) plus, per goroutine,
a hash of everything it has observed so far (each operation and its result).
A deterministic goroutine's local state is a function of what it observed, so
two prefixes with the same fingerprint behave identically from there on and
the second is pruned. This is sound (it never merges states that differ) but
merges less than TLC would: two different histories that happen to reach the
same local state stay separate. Spike measurements, N goroutines doing a
locked increment:

| N | executions without pruning | with pruning |
| --- | --- | --- |
| 2 | 98 | 38 |
| 3 | 3,545 | 206 |
| 4 | not run | 1,122 |

Sleep-set / partial-order reduction is layered on later as an optimisation;
it must not change verdicts, and the conformance suite is what checks that.

**Rules the model must follow, and how we fail loudly.**
- All state shared between goroutines goes through `tla` types. A plain
  captured variable written by one goroutine and read by another is invisible
  to the scheduler. Documented; a `gotlaplus vet` analyzer flags it later.
- Model code must be deterministic apart from `tla.Choose` (no map-order
  dependence, wall clock, or `math/rand`). Replays verify they reach the same
  fingerprint and fail with a clear message if not.
- A goroutine that blocks on a real channel or `sync` primitive never reaches
  a scheduling point; a watchdog reports which goroutine and where.
- Values stored in vars and channels must be hashable by our canonical encoder
  (numbers, strings, bools, structs, arrays, slices, maps). Funcs, channels and
  unsafe pointers are rejected with an error naming the type.
- Unbounded loops make the history grow forever. Hitting `MaxDepth` or
  `MaxStates` is reported as "search was truncated", never as a pass.
- One check runs at a time per process (the drop-in zero-value types find the
  running check through a process-wide handle).

**Liveness (later milestone).** The search already produces a graph of
fingerprints; recording its edges gives us what `Eventually` / `LeadsTo` need:
look for a fair cycle (weak fairness per goroutine) in which the property
never holds, and report it as a lasso. The `Model` API leaves room for
`m.Eventually`, `m.LeadsTo`, `tla.Fair`.

## TLA+ export

A runtime engine cannot turn closures into TLA+, so export is a separate
source-level translator: `gotlaplus export ./pkg -run TestCounter` reads the
model with `go/packages`, and emits a `.tla` (one process per `tla.Go`, a `pc`
per process, channels as sequences, mutexes as owner variables) and a `.cfg`
with the invariants. It supports a documented subset (straight-line code,
`if`, bounded `for`, ints/bools/strings/structs, the `tla` primitives) and
stops with a positioned error on anything else.

Conformance suite: for each example, compare our verdict and counterexample
length against TLC's on the exported spec. Distinct-state counts are compared
only for models where our history-based fingerprint and TLC's `pc`+locals
state coincide; where they differ we say so rather than claim equality. TLC
(Java) is needed only to run this suite in CI, never by users.

## Alternatives considered

- **Interpret the Go subset instead of running it** (compile the model to an
  automaton, explore it like TLC). Exact TLC state counts, real `go`/`chan`
  syntax, no re-execution. Rejected as the default because models could not
  call ordinary Go helpers and a replay would not be real Go you can debug.
  The export translator builds the same front end, so this stays open as a
  second engine.
- **Depth-first stateless search with DPOR** (Loom, detest). Scales further
  but does not give shortest traces or a state graph for liveness.
- **Rewriting real `go`/`chan`/`sync` code via `go test -overlay`.** Attractive
  for the "ordinary Go" promise; planned after milestone 1, on top of the same
  runtime.

## Prior art and overlap

- **k1LoW/detest** (MIT, ~94k lines, very active). Same core technique family:
  in-process, exhaustive-within-bounds schedule exploration, invariants,
  replay tokens, optional partial-order reduction, built on
  `testing/synctest`. Different target: it simulates the *client boundary* of
  real services (a full PostgreSQL/MySQL simulation behind `database/sql`,
  HTTP round-trippers, queues, crash and message-loss injection) to test
  production code. It has no channel/select model, no state hashing (purely
  stateless), no shortest-trace guarantee, no TLA+ export, and is designed to
  be driven by an AI agent skill. Overlap is real in the engine idea and in
  "invariants + replay under go test"; it is small in what the user models.
- **haru0017/diexodos**: explicit `State` struct + guarded actions, BFS,
  liveness with fairness, under `go test`. Closest to TLA+ semantics, but the
  input is a state machine, not goroutines and channels. No licence file.
- **EmanuelCorreaAR/rupurace**: explicit cooperative steps, paused by its
  author after 0.4.1.
- **go-tla, Gomela**: extract models from real Go and need TLC/Spin; no user
  invariants. **tlago, tla-go, gotla**: front ends to TLC for `.tla` files.
- **Loom / Shuttle / Stateright**: the drop-in-primitives idea is Loom's; the
  pending-operation scheduler is the CHESS lineage; BFS with fingerprints is
  Stateright/TLC.

## Milestones

1. Engine: scheduler, `Var`/`Chan`/`Select`/`Mutex`/`RWMutex`/`WaitGroup`/`Once`,
   invariants, asserts, deadlock detection, trace printing, replay, bounds.
   Examples: lost update, bounded queue, dining philosophers, two-phase commit.
2. TLA+ export for the documented subset, conformance suite against TLC in CI.
3. Docs site, README, `gotlaplus vet`.
4. Liveness and fairness; partial-order reduction; overlay rewriting.
