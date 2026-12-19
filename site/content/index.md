title: gotlaplus
summary: A model checker for Go. Write the concurrent part of your design as a Go test and get the shortest goroutine ordering that deadlocks or breaks an invariant.
order: 0
---
## Why

Tests exercise one ordering of your goroutines. The race detector looks at the orderings that happened to occur. A model checker goes through all of them, which is how you find the bug that needs four things to happen in exactly the wrong order.

TLA+ is the usual tool for this. It works well, but the spec is written in another language and lives apart from the code. Here the model is a Go function and a failure is a failing test.

## What's in it

| | |
| --- | --- |
| Primitives | `tla.Mutex`, `tla.RWMutex`, `tla.WaitGroup`, `tla.Once`, `tla.Cond`, channels, `select`, shared variables. They behave like the ones in `sync`. |
| Traces | The search is breadth-first, so you get the shortest failing schedule, with the file and line of each step. |
| Replay | Each failure prints a token that reruns that exact schedule. You can pin it as a regression test or step through it in a debugger. |
| TLC | One option exports the model to TLA+ and runs TLC on it as a second engine. CI checks that the two agree on 36 models. |
| Errors | Things the checker can't handle correctly (a plain `go` statement, a variable shared behind its back, a search that ran out of budget) are reported as errors. They never count as a pass. |
| Dependencies | None. Java is only needed if you use TLC. |

## What it checks

- **Invariants** you register with `tla.Invariant`, in every reachable state.
- **Assertions** you place with `tla.Assert`, whenever a schedule reaches them.
- **Deadlock**: some goroutine is not finished and nothing can run.
- **Panics**: send on a closed channel, unlocking an unlocked mutex, a negative `WaitGroup`, or any panic in your own model code.

Liveness ("this eventually happens") is not checked yet. [What a pass means](limits/) lists the other limits.

## Tried on real bugs

Kubernetes, Docker, etcd, CockroachDB, gRPC and five other Go projects have between them fixed a long list of deadlocks, goroutine leaks and data races. [176 of those bugs](bugs/) are in this repository as models: the design before the fix, and the design after. The checker finds the bug in every "before" and passes every "after".

They are known bugs, taken from two academic studies, and the models are simplified. The [page](bugs/) says exactly what that does and doesn't show.

## Examples

<div class="grid">
<a class="card" href="examples/#lost-update"><h3>lostupdate</h3><p>The classic unsynchronised read-modify-write. Fails in 10 steps.</p></a>
<a class="card" href="examples/#bounded-queue"><h3>boundedqueue</h3><p>A blocking queue that uses <code>Signal</code> where it needs <code>Broadcast</code>. Deadlocks after 34 steps.</p></a>
<a class="card" href="examples/#dining-philosophers"><h3>philosophers</h3><p>Everyone picks up the left fork. Deadlock in 6 steps; ordering the forks fixes it.</p></a>
<a class="card" href="examples/#two-phase-commit"><h3>twophase</h3><p>Two-phase commit with a participant that gives up waiting. Atomicity breaks in 16 steps.</p></a>
</div>
