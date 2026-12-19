title: Getting started
summary: Install the package, write a first model, break it, fix it.
section: Guide
order: 1
---
## Install

```sh
go get github.com/cB-Sigma/gotlaplus
```

You need Go 1.23 or newer. That's the whole setup: the checker is a library, and it has no dependencies of its own.

## A first model

A model is a function. Inside it you use the `tla` package's versions of Go's concurrency primitives, so the checker can see every operation and decide what runs next.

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

`tla.Check` runs the function many times, once per schedule it needs to look at, and fails the test if any of them breaks a property. Run it:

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

The test passes. This time a pass means something specific: the checker visited all 42 reachable states of the model and none of them broke the assertion or deadlocked.

## Checking and running

There are two ways to run a model.

`tla.Check(t, model)` is for tests that should pass. It fails `t` with the trace if a property breaks, if the search couldn't finish within its bounds, or if the model itself is malformed.

`tla.Run(model)` returns a `*tla.Result` and leaves the judgement to you. Use it when a violation is what you expect, for example to keep a known-bad variant around as documentation:

```go
func TestNaiveTableDeadlocks(t *testing.T) {
	res := tla.Run(philosophers.Table(3, false))
	if res.Violation == nil || res.Violation.Kind != tla.Deadlock {
		t.Fatalf("expected a deadlock, got %+v", res)
	}
}
```

## Keep models small

The number of interleavings grows very quickly with the number of goroutines and steps. The useful trick, the same one TLA+ users rely on, is that most design bugs show up in tiny configurations: two or three goroutines, a queue of capacity one, a couple of messages. Start there. If the small model passes, grow it one notch and see whether it still does.

Next: [the primitives you can use in a model](../writing-models/).
