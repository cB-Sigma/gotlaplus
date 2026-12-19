title: How it works
summary: The scheduler, the search, and how states are told apart. Not needed to use the checker, but useful when a result surprises you.
section: Internals
order: 12
---
## One goroutine at a time

Every model goroutine is a real goroutine, but the checker only ever lets one of them run. They are run as coroutines (Go's `iter.Pull`), so switching between them is a direct hand-off with no locks and no OS scheduling involved.

When a goroutine calls a `tla` operation, say `mu.Lock()`, it doesn't perform it. It publishes a description of what it wants to do and parks. Once every goroutine is parked, the scheduler has the complete picture: for each goroutine, the operation it is waiting to perform.

From that it works out which operations are **enabled**. A `Lock` is enabled when the mutex is free. A buffered `Send` is enabled when there is room. An unbuffered `Send` is enabled only together with a matching `Recv` in another goroutine, and the pair is a single step. A `Select` contributes one option per ready case, or its default when none is ready.

The scheduler picks one enabled operation, applies its effect to the shared state, and lets that goroutine run until its next operation. That is one **step**. A state where goroutines remain and nothing is enabled is a deadlock.

Knowing what each goroutine is about to do before choosing is what makes deadlock detection exact, and it is what lets a blocked goroutine simply not be scheduled.

## Searching

Goroutines can't be snapshotted or rewound, so the search is by re-execution. A schedule is a list of choices. To explore a schedule, the checker runs the model from the top and makes those choices in order.

The search is breadth-first: all schedules of length 1, then length 2, and so on. The first violation found is therefore one with the fewest steps possible, which is why traces are short.

After running a schedule, the checker computes a fingerprint of the state it ended in. If that state has been seen before, by a different route, it isn't expanded again. Without this the search would enumerate every interleaving; with it, the search enumerates states, and many interleavings lead to the same one.

## What a state is

Two things:

1. **The value of every `tla` object**: variable contents, channel buffers, who holds each lock, counters, waiters. Values are encoded canonically, so two maps with the same entries are the same state regardless of insertion order.
2. **For each goroutine, a hash of everything it has observed so far**: each operation it performed and what came back.

The second part stands in for the goroutine's program counter and local variables, which the checker can't read. The reasoning is that a deterministic goroutine's future depends only on its code and on what it has seen. Two goroutines that have observed the same sequence of results are in the same place with the same locals.

That reasoning has a premise, namely that the goroutine has no other inputs. So the checker tests it. It remembers what each goroutine did next after each history, and if the same history is ever followed by a different operation, it [stops with an error](../errors/#state-the-checker-cant-see) instead of continuing on a false assumption. It also verifies, each time it re-executes a schedule, that the state it reaches is the one it reached before.

## Replay

A replay token is the list of choices: at step *n*, take the *k*-th enabled operation, where enabled operations are listed in a fixed canonical order. Running a token is the same re-execution the search does, with recording switched on to capture descriptions, source locations and state after each step.

## The TLC bridge

For TLC, the native engine explores the model completely and records an automaton for each goroutine: a node per history, and an edge per (operation, observed result) leading to the next node. Go values become opaque constants; TLC only needs to know whether two values are equal.

The generated module contains these automata as tables, together with a fixed TLA+ definition of each primitive's enabling condition and effect. TLC's `Next` relation is built from those definitions, so TLC computes for itself which steps are possible and where they lead. Its counterexample, a sequence of (goroutine, operation) pairs, is then replayed natively to produce the Go trace.

[Checking with TLC](../tlc/#what-tlc-does-and-doesnt-verify) covers what this does and doesn't independently confirm.

## Further reading

[DESIGN.md](https://github.com/cB-Sigma/gotlaplus/blob/main/DESIGN.md) in the repository goes deeper, including the alternatives that were considered.

The ideas here are borrowed. Controlling a scheduler by intercepting synchronisation operations goes back to Microsoft Research's CHESS. Drop-in replacements for the standard primitives is the approach of [Loom](https://github.com/tokio-rs/loom) for Rust. Breadth-first search over fingerprinted states is how TLC works. [TLA-ts](https://github.com/aidenybai/tla-ts) brought the idea to TypeScript and prompted this project.
