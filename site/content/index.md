title: gotlaplus
summary: A model checker for Go. Write a small concurrent model in Go, run it under go test, and get the shortest interleaving that breaks it.
order: 0
---
## Why this exists

Concurrency bugs live in orderings nobody thought to try. Tests run one ordering, the race detector checks the ones that happened to occur, and review catches what the reviewer can hold in their head. A model checker tries all of them.

TLA+ has done this for decades and is very good at it, but it means learning a new language and keeping a separate spec in step with the code. gotlaplus takes the same idea and keeps you in Go: the model is a Go function, the properties are Go functions, and a failure is a failing test.

<div class="grid">
<div class="card"><h3>Just Go</h3><p>No Java, no separate tool, no dependencies. <code>tla.Mutex</code> where you'd write <code>sync.Mutex</code>, <code>tla.NewChan</code> where you'd write <code>make(chan T)</code>.</p></div>
<div class="card"><h3>Shortest counterexample</h3><p>The search is breadth-first, so the trace you get is the shortest one there is, with the file and line of every step.</p></div>
<div class="card"><h3>Replayable</h3><p>Every failure comes with a token that reruns exactly that schedule. Pin it as a regression test, or step through it in a debugger.</p></div>
<div class="card"><h3>Cross-checked against TLC</h3><p>One option exports the model to TLA+ and has TLC check it too. CI requires both engines to agree on 36 models.</p></div>
<div class="card"><h3>Loud about what it can't do</h3><p>A stray <code>go</code> statement, a hidden shared variable, a search that hit its bound: each is an error with an explanation, never a quiet pass.</p></div>
<div class="card"><h3>Lives in go test</h3><p>Models are ordinary tests. They run in CI next to everything else and fail the build the same way.</p></div>
</div>

## What it checks

- **Invariants** you register with `tla.Invariant`, in every reachable state.
- **Assertions** you place with `tla.Assert`, whenever a schedule reaches them.
- **Deadlock**: some goroutine is not finished and nothing can run.
- **Panics**: send on a closed channel, unlocking an unlocked mutex, a negative `WaitGroup`, or any panic in your own model code.

Liveness ("this eventually happens") is not checked yet. [What a pass means](limits/) is honest about the rest.

## Examples

<div class="grid">
<a class="card" href="examples/#lost-update"><h3>lostupdate</h3><p>The classic unsynchronised read-modify-write. Fails in 10 steps.</p></a>
<a class="card" href="examples/#bounded-queue"><h3>boundedqueue</h3><p>A blocking queue that uses <code>Signal</code> where it needs <code>Broadcast</code>. Deadlocks after 34 steps.</p></a>
<a class="card" href="examples/#dining-philosophers"><h3>philosophers</h3><p>Everyone picks up the left fork. Deadlock in 6 steps; ordering the forks fixes it.</p></a>
<a class="card" href="examples/#two-phase-commit"><h3>twophase</h3><p>Two-phase commit with a participant that gives up waiting. Atomicity breaks in 16 steps.</p></a>
</div>
