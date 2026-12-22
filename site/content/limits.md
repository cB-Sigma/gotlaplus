title: What a pass means
nav: What a pass means
summary: What you know when a check passes, and what you don't.
section: Reference
order: 11
---
## In plain words

When `tla.Check` passes, gotlaplus tried every order in which the goroutines in your test could take their steps, and every choice you gave it with `tla.Choose`. In none of them did a check fail, the code panic, or the goroutines get stuck. It did not sample or guess: it went through all of them.

That is a statement about the test you wrote. It is not a statement about your whole program.

## The precise claim

> For the model you wrote, in every state reachable under any interleaving of its goroutines and any outcome of its `tla.Choose` calls, no invariant is false, no assertion fails, nothing panics, and (unless you turned it off) there is no deadlock.

The words: a *model* is the function you passed to `tla.Check`. An *interleaving* is one order in which the goroutines take turns. A *state* is a snapshot of every `tla` variable, lock and channel plus where each goroutine has got to. An *invariant* is a rule you registered with `tla.Invariant` that must be true in every state. A *deadlock* is a state where some goroutine hasn't finished and none can move.

Every reachable state was visited; nothing was sampled. But the statement is about the model and nothing else.

## What it doesn't say

**It says nothing about code the model doesn't contain.** The model is a simplified picture of your system. If the real code has a path the model leaves out, the checker never saw it. Whether the model matches the code is up to you.

**It only holds for the size you checked.** A pass with 2 participants is not a proof for 5. Most concurrency bugs do show up at small sizes, but that is experience, not a guarantee.

**It checks that nothing bad happens, not that something good eventually does.** (The usual names are *safety* and *liveness*.) A request that is never answered because everything is stuck is caught as a deadlock. A request that is never answered while other work keeps going is not caught.

**It assumes each step happens all at once.** Every `tla` operation completes in one go and every goroutine sees its result straight away. That matches properly synchronised Go. It doesn't model what the Go memory model permits for racy code, so use the race detector for that.

## Practical limits

**The number of orders grows fast.** The search re-runs the model from the start for each transition it explores, and it doesn't yet have partial-order reduction (the technique that skips interleavings which only differ in the order of independent steps). Models with three or four goroutines doing a handful of steps each finish in well under a second. Much beyond that, expect seconds to minutes. See [the measured examples](../examples/#sizes-and-times).

**One check at a time per process.** Checks in tests marked `t.Parallel` work, but run one after another.

**Fingerprints are hashes.** Visited states are remembered by a 128-bit fingerprint. Two different states colliding is possible in principle and would make the search skip one of them. At a million states the chance is around 10<sup>-27</sup>. TLC makes the same trade with 64 bits.

**Not modelled yet:**

- `context` cancellation, timers, `time.After`. Model a timeout with a `Default` case or a `tla.Choose`.
- nil channels (rejected with an error).
- `sync/atomic` types (use `tla.Var`), `sync.Pool`, `sync.Map`.
- Spurious wakeups from `Cond.Wait`. Go's `sync.Cond` doesn't have them either.

## How this compares to Gobra

[Gobra](https://github.com/viperproject/gobra) is a verifier for Go from ETH Zurich. It does a different and stronger job.

| | Gobra | gotlaplus |
| --- | --- | --- |
| What it does | Proves properties with a solver | Tries every order of a small test |
| What you write | Annotations on your real code: preconditions, postconditions, permissions | A separate small test, no annotations |
| A pass covers | All inputs and all sizes | The test you wrote, at the size you wrote it |
| A failure gives you | The annotation that could not be proved | The shortest sequence of steps that breaks it, which you can rerun |
| Setup | Java, Z3 and its own build | `go get`, then `go test` |

Gobra proves memory safety, crash safety, data-race freedom and your own specifications. gotlaplus proves nothing of that kind: it searches, and a pass means the search found nothing within its bounds.

Pick Gobra when you need a guarantee about the real code for every input and can afford to annotate it. Pick gotlaplus when you want to find an ordering bug in a design quickly and see the steps.

## How much to trust the checker itself

What backs it up:

- A test suite for each primitive, including the cases that must be rejected.
- The [conformance suite](https://github.com/cB-Sigma/gotlaplus/tree/main/conformance): 36 models checked by both the native engine and TLC, which must agree on the verdict, the shortest counterexample length and the number of distinct states.
- A mutation test that deliberately breaks the TLA+ semantics in five different ways and requires every one to show up as a disagreement, so the cross-check is known to be able to fail.
- Runtime checks that the model is deterministic and that goroutines aren't reading hidden state, on every search.

There is no formal proof of the engine and it hasn't had years of use. If you find a model where it gives a wrong answer, please report it.
