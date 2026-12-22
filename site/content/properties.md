title: Properties
summary: What the checker verifies: invariants, assertions, deadlock and panics.
section: Go library
order: 6
---
## Invariants

An invariant is a condition that must hold in every state the model can reach, not only at the end.

```go
tla.Invariant("queue never exceeds its capacity", func() bool {
	return len(items.Load()) <= capacity
})
```

Register it at the top of the model, after creating the objects it reads. From then on the checker evaluates it after every step of every schedule. Inside the function, `Load` on a `Var` and `Len` on a `Chan` read the current state without counting as a step. An invariant must only read: scheduling operations such as `Store`, `Lock` or `Send` are rejected there.

Two-phase commit's atomicity property is a typical one:

```go
tla.Invariant("atomicity: no commit alongside an abort", func() bool {
	var anyCommitted, anyAborted bool
	for _, s := range states {
		switch s.Load() {
		case committed:
			anyCommitted = true
		case aborted:
			anyAborted = true
		}
	}
	return !(anyCommitted && anyAborted)
})
```

When it fails, the trace ends at the first state that breaks it:

```
tla: invariant "x stays small" violated
shortest schedule: 2 steps (4 states explored in 400µs)

         initial state
       x = 0
  1  g1  update x: 0 -> 1  model_test.go:38
       x = 1
  2  g2  update x: 1 -> 2  model_test.go:39
       x = 2
```

## Assertions

An assertion is a condition at one point in the code.

```go
got := count.Load()
tla.Assert(got == 2, "lost update: count is %d after 2 increments", got)
```

Use an assertion when the property is about a moment ("after `Wait` returns, the count is 2") and an invariant when it is about all moments ("the count never exceeds 2"). Use `tla.Assert` rather than `t.Fatal` inside a model: the checker needs to see the failure to produce a trace for it.

## Deadlock

If some goroutine hasn't finished and no goroutine can take a step, that's a deadlock. There is nothing to declare; it is always checked. The report says what each goroutine was waiting for:

```
tla: deadlock: no goroutine can make progress
shortest schedule: 6 steps (29 states explored in 3.6ms)
  main is blocked at philosophers.go:38: wait for waitgroup#1
  phil0 is blocked at philosophers.go:32: lock fork1
  phil1 is blocked at philosophers.go:32: lock fork2
  phil2 is blocked at philosophers.go:32: lock fork0
```

Some models are meant to end with goroutines still waiting, such as a server loop blocked on a channel nobody will write to again. Pass `tla.IgnoreDeadlock()` for those.

## Panics

A panic anywhere in the model is a violation, reported with the schedule that led to it and the stack of your own frames:

```
tla: panic in model: send on closed channel ch
shortest schedule: 2 steps (3 states explored in 200µs)

           initial state
       ch = []
  1  main  close ch                          model_test.go:45
       ch = [] closed
  2  g1    send ch <- 1 on a closed channel  model_test.go:44
```

The primitives panic where their real counterparts do: send on a closed channel, closing a closed channel, unlocking a mutex that isn't locked, a `WaitGroup` counter going negative. A nil-map write or an index out of range in your own code is caught the same way.

## Not yet: liveness

"Every request is eventually answered" is a liveness property, and checking it needs fairness assumptions and cycle detection that aren't built yet. Deadlock detection covers the most common way such properties fail (everything stops), but a model that spins forever without making progress is not detected as a failure. It is on the roadmap.
