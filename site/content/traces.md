title: Reading a trace and replaying it
nav: Traces and replay
summary: How to read a counterexample, rerun it deterministically, and keep it as a regression test.
section: Go library
order: 7
---
## Anatomy of a trace

```
tla: invariant "atomicity: no commit alongside an abort" violated
shortest schedule: 16 steps (462 states explored in 38.1ms)

                    initial state
        p0 = working, vote0 = [], decision0 = [], p1 = working, vote1 = [], ...
   ...
   9  participant1  send vote1 <- true           twophase.go:70
        vote1 = [true]
  10  participant1  select: default              twophase.go:74
  11  participant1  store p1 = aborted           twophase.go:85
        p1 = aborted
  12  coordinator   receive vote0 -> true        twophase.go:102
        vote0 = []
  13  coordinator   receive vote1 -> true        twophase.go:102
        vote1 = []
  14  coordinator   send decision0 <- commit     twophase.go:111
        decision0 = [commit]
  15  participant0  receive decision0 -> commit  twophase.go:74
        decision0 = []
  16  participant0  store p0 = committed         twophase.go:77
        p0 = committed
```

The first line is what went wrong. The second tells you the schedule is the shortest one that gets there, and how much of the state space was searched to find it.

Each numbered row is one step:

- the **goroutine** that moved,
- the **operation** and its result (`load count = 0`, `receive vote0 -> true`),
- the **file and line** in your model.

The indented line under a step lists the objects whose state changed. Steps that only read, like a `Load`, have none.

Reading this one: participant 1 votes yes (step 9), then at step 10 its `select` takes the default branch because no decision has arrived yet, and it aborts on its own. The coordinator never learns about that. It sees two yes votes and tells participant 0 to commit. One aborted, one committed.

Because the search is breadth-first, there are no irrelevant detours in a trace. Every step is there because the failure needs it, or because it is the setup every schedule shares.

## Replaying

A trace ends with two lines:

```
replay this schedule:  GOTLA_REPLAY=v1:0.0.0.1.0.0.0.0.0.0 go test -run '^TestCounter$'
or pin it in a test:   tla.Replay(t, "v1:0.0.0.1.0.0.0.0.0.0", model)
```

The token encodes the schedule: at each step, which of the possible moves was taken. With `GOTLA_REPLAY` set, `tla.Check` skips the search and runs only that schedule. It is the same Go code on the same goroutines, so you can add print statements, or set a breakpoint in the model and step through the failing interleaving in a debugger.

## Regression tests

Once you've fixed a bug, you can pin its schedule:

```go
func TestLostUpdateStaysFixed(t *testing.T) {
	tla.Replay(t, "v1:0.0.0.1.0.0.0.0.0.0", model)
}
```

`tla.Replay` fails if that schedule still breaks a property. Keep the full `tla.Check` as well; the pinned test only covers one path.

A token is tied to the shape of the model. If you change the model so that the schedule no longer fits (a step picks a move that doesn't exist), replay stops and says the model has changed since the token was recorded, instead of running some other schedule.

## Using the result in code

`tla.Run` returns the same information as data:

```go
res := tla.Run(model)
if v := res.Violation; v != nil {
	fmt.Println(v.Kind)      // tla.Deadlock, tla.InvariantViolated, ...
	fmt.Println(v.Replay)    // the token
	for _, step := range v.Trace {
		fmt.Println(step.Index, step.Goroutine, step.Op, step.Location)
	}
	fmt.Print(v.Format(res)) // the text shown above
}
```
