title: What a pass means
nav: What a pass means
summary: Exactly what is established when a check passes, and the limits you should know about.
section: Reference
order: 11
---
## The claim

When `tla.Check` passes, this has been established:

> For the model you wrote, in every state reachable under any interleaving of its goroutines and any outcome of its `tla.Choose` calls, no invariant is false, no assertion fails, nothing panics, and (unless you turned it off) there is no deadlock.

That is an exhaustive statement, not a statistical one. It is also a statement about the model and nothing else.

## What it doesn't say

**It says nothing about code the model doesn't contain.** The model is a simplified picture of your system. If the real code has a path the model leaves out, the checker never saw it. Keeping the model honest is your side of the bargain.

**It only holds for the size you checked.** A pass with 2 participants is not a proof for 5. In practice most concurrency bugs show up at small sizes, which is why this is useful at all, but it is an empirical observation and not a theorem.

**It covers safety, not liveness.** "Nothing bad happens" is checked. "Something good eventually happens" is not, except in the form of deadlock.

**It assumes sequentially consistent memory.** Each `tla` operation is atomic and immediately visible to every goroutine. That matches properly synchronised Go. It doesn't model what the Go memory model permits for racy code, so use the race detector for that.

## Practical limits

**State spaces grow fast.** The search re-runs the model from the start for each transition it explores, and it doesn't yet have partial-order reduction (the technique that skips interleavings which only differ in the order of independent steps). Models with three or four goroutines doing a handful of steps each finish in well under a second. Much beyond that, expect seconds to minutes. See [the measured examples](../examples/#sizes-and-times).

**One check at a time per process.** Checks in tests marked `t.Parallel` work, but run one after another.

**Fingerprints are hashes.** Visited states are remembered by a 128-bit fingerprint. Two different states colliding is possible in principle and would make the search skip one of them. At a million states the chance is around 10<sup>-27</sup>. TLC makes the same trade with 64 bits.

**Not modelled yet:**

- `context` cancellation, timers, `time.After`. Model a timeout with a `Default` case or a `tla.Choose`.
- nil channels (rejected with an error).
- `sync/atomic` types (use `tla.Var`), `sync.Pool`, `sync.Map`.
- Spurious wakeups from `Cond.Wait`. Go's `sync.Cond` doesn't have them either.

## How much to trust the checker itself

A fair question for any verification tool. What there is:

- A test suite for each primitive, including the cases that must be rejected.
- The [conformance suite](https://github.com/cB-Sigma/gotlaplus/tree/main/conformance): 36 models checked by both the native engine and TLC, which must agree on the verdict, the shortest counterexample length and the number of distinct states.
- A mutation test that deliberately breaks the TLA+ semantics in five different ways and requires every one to show up as a disagreement, so the cross-check is known to be able to fail.
- Runtime checks that the model is deterministic and that goroutines aren't reading hidden state, on every search.

What there isn't: a formal proof of the engine, or years of production use. It is a young project. If you find a model where it gives a wrong answer, that is the most valuable bug report there is.
