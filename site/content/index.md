title: gotlaplus
summary: Model check Go code. gotlaplus runs your test in every order it could happen and shows you the steps that break it.
order: 0
---
## Why a small test, and not my whole program?

You don't point gotlaplus at a whole program. You write a short test of the one piece you're worried about: two goroutines and the queue between them, or a cache and the three methods that change it.

There are three reasons. To try every order, gotlaplus has to decide which goroutine moves next, so the test uses `tla.Mutex`, `tla.NewChan` and `tla.Go` where your code uses `sync.Mutex`, `make(chan)` and `go`. It runs the test again from the start for each order, and you can't do that with a real database write or network call. And the number of orders grows so fast that a whole program would never finish, while a small piece takes milliseconds.

## It isn't only for goroutines

The same thing works for ordinary code with tricky state. Let gotlaplus pick which method to call next and with what argument, and it tries every sequence of calls up to a length you choose.

```go
ring := New(2)
var want []int // what a correct queue would hold
for i := 0; i < 6; i++ {
	if tla.Choose("push", "pop") == "push" {
		v := tla.Choose(1, 2)
		if ring.Push(v) {
			want = append(want, v)
		}
	} else if _, ok := ring.Pop(); ok {
		want = want[1:]
	}
	tla.Assert(ring.Len() == len(want),
		"Len is %d with %d queued", ring.Len(), len(want))
}
```

```
tla: assertion failed: Len is -1 with 2 queued
shortest schedule: 7 steps (132 states explored in 1.4ms)

  1  main  choose push
  2  main  choose 1
  3  main  choose push
  4  main  choose 1
  5  main  choose pop
  6  main  choose push
  7  main  choose 1
```

Push, push, pop, push, and `Len` is wrong. That is a shortened version of [`examples/ringbuffer`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/ringbuffer): a queue whose `Len` goes wrong once it has wrapped around.

## Tried on real bugs

These are bugs that the projects found and fixed themselves, years ago. gotlaplus did not discover them. Each one was rewritten as a small test, and gotlaplus fails the old version and passes the fixed one.

<ul class="bugs">
<li><b>Kubernetes</b>The API server waited for a request with a timeout. When the timeout won, the goroutine doing the work stayed stuck forever, trying to hand over a result nobody was waiting for. <small><a href="https://github.com/kubernetes/kubernetes/pull/5316">#5316</a> · found in 2 steps</small></li>
<li><b>etcd</b>Handing out a login token held a lock while passing the token to a background goroutine. That goroutine sometimes needed the same lock first, and then both waited on each other. <small><a href="https://github.com/etcd-io/etcd/pull/7492">#7492</a> · found in 12 steps</small></li>
<li><b>Docker</b>Deleting a storage device took two locks, let go of one, and took it again. A second delete could slip in between and each ended up holding the lock the other needed. <small><a href="https://github.com/moby/moby/pull/4951">#4951</a> · found in 5 steps</small></li>
</ul>

[See all <!--bugs:count-->](bugs/), from Kubernetes, Docker, etcd, CockroachDB, gRPC and five other projects.

## What it catches

- Goroutines that end up waiting on each other forever (a deadlock).
- A goroutine that can never finish after the rest of the program has moved on (a leak).
- A check you wrote with `tla.Assert` that fails in some order.
- A rule you said must always be true, with `tla.Invariant`, that is false at some point.
- Panics: sending on a closed channel, unlocking a mutex that isn't locked, a negative `WaitGroup` counter, or a panic in your own code.

It does not yet check that something eventually happens, and a pass only covers the test you wrote at the size you wrote it. [What a pass means](limits/) spells that out.

## Docs

| Page | What it covers |
| --- | --- |
| [Getting started](getting-started/) | Install, write a first test, break it, fix it |
| [Writing models](writing-models/) | The `tla` versions of mutexes, channels, `select` and the rest |
| [Properties](properties/) | Saying what must be true, and what counts as a failure |
| [Reading a trace](traces/) | How to read the steps, and how to rerun them |
| [Examples](examples/) | Five small problems, broken and fixed |
| [Real bugs](bugs/) | The full list of <!--bugs:count--> |
| [Coding agents](agents/) | Using it from an agent |
| [Checking with TLC](tlc/) | Exporting to TLA+ and running the TLC checker as a second opinion |
| [What a pass means](limits/) | What is and isn't proved, and the limits |
