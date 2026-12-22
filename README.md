# gotlaplus

[![CI](https://github.com/cB-Sigma/gotlaplus/actions/workflows/ci.yml/badge.svg)](https://github.com/cB-Sigma/gotlaplus/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/cB-Sigma/gotlaplus/tla.svg)](https://pkg.go.dev/github.com/cB-Sigma/gotlaplus/tla)

Formally verify Go code.

Docs: **https://cb-sigma.github.io/gotlaplus/**

## How it works

1. Write a Go test with `tla.Check`
2. `go test` checks every order the code can run in
3. Get any violations, with the steps that caused them

Two goroutines add 1 to a counter:

```go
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

A normal test of this code passes almost every time. Under gotlaplus it fails
every time, with the reason:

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

Steps 3 and 4: both goroutines read 0 before either writes. Add a `tla.Mutex`
and the test passes, with all 42 states checked.

## Install

Paste this prompt into your coding agent:

```
Read https://cb-sigma.github.io/gotlaplus/llms.txt, then use gotlaplus to formally verify the Go code in this project. Show me each violation it finds with the steps that cause it, and ask before you change any code.
```

Or install it yourself:

```sh
go get github.com/cB-Sigma/gotlaplus
```

Go 1.23 or newer. No dependencies.

## Bugs reproduced: 176

gotlaplus reproduces these bugs. The projects had already found and fixed
them; each one is rewritten here as a small test that fails before the fix and
passes after.

| Project | Bug | Found in |
| --- | --- | --- |
| Kubernetes [#5316](https://github.com/kubernetes/kubernetes/pull/5316) | A request that timed out left its worker goroutine blocked forever on an unbuffered channel. | 2 steps |
| etcd [#7492](https://github.com/etcd-io/etcd/pull/7492) | Assigning a token sent on a channel while holding a mutex the receiver needed. | 12 steps |
| Docker [#4951](https://github.com/moby/moby/pull/4951) | Two `DeleteDevice` calls took the device lock and the global lock in opposite orders. | 5 steps |

[View 173 more](https://cb-sigma.github.io/gotlaplus/bugs/). The code is in [`examples/realbugs`](examples/realbugs).

## Examples

| Example | Bug | Found in |
| --- | --- | --- |
| [`lostupdate`](examples/lostupdate) | Two goroutines read a counter, then both write it | 10 steps |
| [`ringbuffer`](examples/ringbuffer) | No goroutines. A queue whose `Len` is wrong after it wraps | 7 steps |
| [`philosophers`](examples/philosophers) | Everyone takes the left fork first | 6 steps |
| [`twophase`](examples/twophase) | Two-phase commit where a participant times out and aborts alone | 16 steps |
| [`boundedqueue`](examples/boundedqueue) | A blocking queue that calls `Signal` where it needs `Broadcast` | 34 steps |

## <a name="tlc"></a>TLC

```go
tla.Check(t, model, tla.WithTLC())    // export to TLA+ and let TLC decide
tla.Check(t, model, tla.CrossCheck()) // both engines must agree
```

Needs Java and `tla2tools.jar` (`GOTLA_TLA2TOOLS`, or `GOTLA_TLC_DOWNLOAD=1`
to fetch release 1.7.4). CI runs [36 models](conformance) through both engines
and requires the same result, the same shortest trace length and the same
number of states. [Details](https://cb-sigma.github.io/gotlaplus/tlc/).

## Limits

A pass means that no reachable state of *the model you wrote, at the size you
wrote it,* breaks a property. It says nothing about code the model leaves out.

- It checks that nothing bad happens. It doesn't yet check that something
  good eventually does, apart from noticing a deadlock.
- State spaces grow quickly, and there's no partial-order reduction yet. Three
  or four goroutines with a handful of steps each finish in well under a
  second. Larger models can take minutes.
- `context`, timers and `sync/atomic` types aren't modelled. A timeout is a
  `tla.Choose` or a `Default` case; an atomic is a `tla.Var`.
- One check runs at a time per process.
- The project is young. The engine is tested against TLC, but it has no
  formal proof and not much mileage. If it ever gives you a wrong answer, I'd
  very much like to see the model.

The docs have [the long version](https://cb-sigma.github.io/gotlaplus/limits/).

## How this compares to Gobra

[Gobra](https://github.com/viperproject/gobra) proves properties of annotated
Go code with a solver: memory safety, crash safety, data-race freedom and your
own specifications, for all inputs. gotlaplus proves nothing of that kind. It
tries every order of a small test you write and shows the shortest failure,
with no annotations and nothing to install beyond `go get`. A pass covers that
test at that size and no more.

Pick Gobra when you need a guarantee about the real code. Pick gotlaplus when
you want to find an ordering bug in a design quickly and see the steps.
[More](https://cb-sigma.github.io/gotlaplus/limits/#how-this-compares-to-gobra).

## About

gotlaplus is a project by Abhinav Gautam.

Under the hood, each goroutine in the test runs one step at a time, and the
checker tries every order of those steps breadth-first, so the first failure
it finds is the shortest. [DESIGN.md](DESIGN.md) has the details.

The ideas come from CHESS, [Loom](https://github.com/tokio-rs/loom), TLC and
[Stateright](https://github.com/stateright/stateright).
[TLA-ts](https://github.com/aidenybai/tla-ts) did this for TypeScript and is
the reason I started.

## License

MIT
