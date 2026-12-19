# gotlaplus design

This describes how gotlaplus works today and why. The README covers how to
use it.

## Goals

- The input is ordinary-looking Go: goroutines, channels, select, mutexes.
- Checking is native by default. A user needs nothing but `go get`.
- A check is a `go test` case, and a violation is a readable, replayable
  trace: the shortest one.
- TLC is available as a second engine, behind one switch, so its verdict can
  be used or compared with the native one.
- Anything the checker cannot handle is an error with an explanation, never a
  silent approximation.

## The scheduler

Each model goroutine is a real goroutine, but exactly one runs at a time.
Every operation on a `tla` primitive is a scheduling point: the goroutine
publishes the operation it wants to perform and parks. When every goroutine is
parked the scheduler knows all pending operations, so it can compute exactly
which transitions are enabled:

- a send on a full channel, a lock on a held mutex, a `Wait` on a non-zero
  wait group are not enabled;
- an unbuffered send is enabled only together with a pending receive on the
  same channel, and the two fire as one transition;
- a `select` contributes one transition per case that can proceed, and its
  `default` only when no case can proceed on its own;
- `Signal` contributes one transition per waiter it could wake.

The scheduler evaluates the invariants in that state, picks a transition,
applies its effect and resumes the goroutine until its next operation. A state
with unfinished goroutines and no enabled transition is a deadlock. A new
goroutine runs up to its first operation as part of the step that started it,
since it cannot affect shared state before then.

Handing control between the scheduler and a goroutine uses `iter.Pull`
coroutines: a direct switch with no trip through the Go scheduler. The first
version used channels and spent most of its time waking OS threads; coroutines
made the search several times faster.

A few primitives are modelled in two steps because Go's are: `RWMutex.Lock`
first announces the writer (which stops new readers) and then waits for
current readers, which is what makes a recursive `RLock` deadlock against a
writer, as it does in Go. `Cond.Wait` joins the waiters, unlocks, waits to be
woken and locks again.

## The search

Breadth-first over schedules. A model's state lives in Go stacks and cannot be
snapshotted, so every schedule prefix is re-executed from the start of the
model. Breadth-first order is what makes the first violation found the
shortest one.

**State identity.** A state's fingerprint covers the value of every `tla`
object (through a canonical, type-tagged encoding of Go values) and, per
goroutine, a running hash of everything it has observed: each operation and
its result. A deterministic goroutine's local state is a function of what it
has observed (and, for a child, of what its parent had observed when starting
it), so two prefixes with equal fingerprints behave identically from there on
and the second is not expanded. This never merges states that differ. It
merges less than a checker that can see local variables would: two different
histories that reach the same local state stay separate, which also means a
goroutine that loops forever has infinitely many states and must be bounded.

**Determinism check.** Re-executing a prefix must reproduce the fingerprint
recorded for it. If it does not, the model depends on something the checker
does not control, and the check stops with an error.

## Failing loudly

- A goroutine that blocks on a real channel, mutex or sleep never reaches a
  scheduling point. The search runs under a watchdog that reports which
  goroutine and where; the process then refuses further checks, because the
  abandoned goroutines could wake up at any time.
- An operation called from a goroutine the scheduler did not start (a `go`
  statement) is detected by goroutine identity during the first executions of
  a check and reported.
- A value the encoder cannot fingerprint (a func, a channel, an unsafe
  pointer) is an error naming the type.
- Scheduling operations inside an invariant are an error.
- Hitting `MaxDepth` or `MaxStates` makes the result incomplete, and `Check`
  fails on an incomplete result.

One rule is not enforced yet: shared state must live in `tla` types. A plain
variable shared between goroutines is invisible to the scheduler.

## Counterexamples and replay

A schedule is a list of indices into the canonically ordered set of enabled
transitions, printed as a token. Replaying walks the token one step at a time
and reports the violation where it occurs. A token that no longer fits the
model is reported as such.

## TLC as a second engine

A running closure cannot be turned into TLA+ text. Two designs were possible:

1. **Translate Go source to TLA+.** Produces an idiomatic spec, but only for a
   subset of Go, and it is a compiler: models using helpers, closures over
   loop variables, methods or generics would be refused.
2. **Record behaviour, define semantics.** Run the model natively and record,
   per goroutine, a tree: one node per distinct history, edges labelled with
   the operation taken and the result observed. Emit the trees as TLA+ tables
   next to fixed TLA+ definitions of every primitive, and let TLC explore the
   interleavings.

gotlaplus does the second. It works for every model the native engine accepts
(with the two restrictions below) and its state definition is the same as the
native one, so distinct-state counts can be compared directly.

What this buys, and what it does not: TLC re-derives enabledness, all
interleavings, the semantics of each primitive, deadlock and the reachable
state space from independent definitions. The spec has an `unexplored` flag
that TLC sets if it ever reaches a (node, operation, observation) the native
search never recorded, and an invariant that the flag stays false; that is how
a behaviour missed by the native engine shows up. TLC does not re-derive what
goroutine bodies compute or whether a Go invariant holds in a state; those are
executed and recorded (invariants as the set of states where they returned
false).

Mapping back: the spec carries a `last` variable naming the transition taken
into each state (kept out of state identity with a `VIEW`). TLC's trace is
read as a list of transitions, run natively with recording on, and printed as
an ordinary Go trace with a replay token. If TLC's schedule does not reproduce
natively, that is reported as a disagreement.

Cross-check compares the verdict, the length of the shortest counterexample
and, for passing models, the number of distinct states.

Restrictions in TLC mode, both reported with an explanation:

- the native search has to complete within its bounds, since TLC needs every
  goroutine's full tree;
- object identity must not depend on the schedule. Objects made with a
  constructor are identified by their creator and creation order. A zero-value
  object is identified when first used, and if which goroutine gets there
  first depends on the schedule, the same point in a goroutine would have two
  different pending operations.

The conformance suite runs the examples and at least one model per primitive
under both engines. A mutation test alters the TLA+ semantics in several ways
and requires each to be detected.

## What is next

- **Liveness.** The search already has the state graph; recording its edges
  allows looking for fair cycles in which a property never holds. On the TLC
  side the recorded-state approach extends to temporal properties over
  recorded predicates.
- **Reduction.** Sleep sets or partial-order reduction to cut the number of
  re-executions, and parallel workers. Any reduction has to leave verdicts and
  shortest-trace lengths unchanged, which the conformance suite can check.
- **Source-level export** for a documented subset, producing idiomatic TLA+.
- **An analyzer** for the rules that are not enforced at run time.

## Prior art

- [Loom](https://github.com/tokio-rs/loom) (Rust): drop-in primitives under a
  controlled scheduler.
- CHESS: scheduling at the level of pending synchronisation operations.
- TLC and [Stateright](https://github.com/stateright/stateright):
  breadth-first search over hashed states.
- [detest](https://github.com/k1LoW/detest) (Go): exhaustive schedule
  exploration of production code at its `database/sql`, HTTP and queue
  boundaries, built on `testing/synctest`, stateless, with optional
  partial-order reduction. Same family of technique, different target: it has
  no channel or select model and no TLA+ connection.
- [diexodos](https://github.com/haru0017/diexodos) (Go): explicit state type
  and guarded actions, with liveness and fairness.
- [go-tla](https://github.com/fanyang89/go-tla),
  [Gomela](https://github.com/nicolasdilley/Gomela): extract models from real
  Go for TLC or Spin.
- [TLA-ts](https://github.com/aidenybai/tla-ts): the same idea for
  TypeScript, and the prompt for this project.
