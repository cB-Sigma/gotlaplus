title: The Go library
nav: Getting started
summary: Install the package, write a first test, watch it fail, fix it.
section: Go library
order: 4
---
This is the other way to use gotlaplus. Instead of handing a plain Go file to [`gotlaplus check`](../check/), you write the model as a Go test, with `tla.Mutex`, `tla.NewChan` and `tla.Go` in place of the real ones. The model is running Go code, so it can use maps, interfaces and anything else the translator refuses. The price is that you write it by hand.

## Install

```sh
go get github.com/cB-Sigma/gotlaplus
```

You need Go 1.23 or newer. The checker is a library with no dependencies.

## A first test

You write an ordinary Go test and hand a function to `tla.Check`. Inside that function you use the `tla` package's versions of mutexes, channels and `go`, so that gotlaplus can see each step and decide which goroutine takes the next one. The docs call this function a **model**: a small stand-in for the piece of your program you want checked.

Here are two goroutines incrementing a counter without a lock:

```go
package counter

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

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

`tla.Check` runs the function many times, each time letting the goroutines take their steps in a different order, and fails the test if any order goes wrong. Run it:

```sh
go test
```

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

Steps 3 and 4 are the bug: both goroutines read 0 before either writes. Each then stores 1, and one increment is gone.

Three words in that output come up everywhere in these docs:

- A **schedule** is one particular order in which the goroutines took their steps. This one has 10 steps, and it is the shortest that fails.
- A **state** is a snapshot: the value of every `tla` variable, lock and channel, and where each goroutine has got to. "38 states explored" means the checker saw 38 different snapshots before it found the bad one.
- A **trace** is the list of steps printed above.

## Fix it

Put a mutex around the read and the write:

```go
var mu tla.Mutex

wg.Go(func() {
	mu.Lock()
	v := count.Load()
	count.Store(v + 1)
	mu.Unlock()
})
```

The test passes. That means every order was tried (42 states in all), and in none of them did the check fail or the goroutines get stuck.

## Checking and running

There are two ways to run a model.

`tla.Check(t, model)` is for tests that should pass. It fails `t` with the trace if something goes wrong in any order, if there were too many orders to finish (it never reports a pass it didn't earn), or if the model breaks one of the rules.

`tla.Run(model)` returns a `*tla.Result` and leaves the judgement to you. Use it when a failure is what you expect, for example to keep a known-bad version around as documentation:

```go
func TestNaiveTableDeadlocks(t *testing.T) {
	res := tla.Run(philosophers.Table(3, false))
	if res.Violation == nil || res.Violation.Kind != tla.Deadlock {
		t.Fatalf("expected a deadlock, got %+v", res)
	}
}
```

## Keep it small

The number of possible orders grows very quickly with the number of goroutines and steps. Most bugs of this kind already show up at tiny sizes: two or three goroutines, a queue that holds one item, a couple of messages. Start there, and make the test bigger only once the small one passes.

## Why one piece, and not the whole program

- The checker has to decide which goroutine moves next, so the test uses `tla.Mutex`, `tla.NewChan` and `tla.Go` in place of `sync.Mutex`, `make(chan)` and `go`.
- It reruns the test from the start for each order. A real database write or network call can't be rerun like that.
- The number of orders grows too fast for a whole program to finish.

Next: [the primitives you can use in a model](../writing-models/).
