title: Examples
summary: Five small models, each with a broken variant and a fixed one. All of them live in the repository and run with go test ./examples/...
section: Go library
order: 8
---
Each example is a package under [`examples/`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples). Its tests check that the broken variant fails in the expected way and that the fixed one passes.

## Lost update

[`examples/lostupdate`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/lostupdate)

Two goroutines do `v := count.Load(); count.Store(v + 1)`. The checker finds the schedule where both read before either writes. Holding a mutex across the two operations, or using `count.Update`, makes it pass.

This is the model from [Getting started](../getting-started/).

## Bounded queue

[`examples/boundedqueue`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/boundedqueue)

A blocking queue built from a mutex and one condition variable that both producers and consumers wait on:

```go
func (q *queue) Get() int {
	q.mu.Lock()
	for len(q.items.Load()) == 0 {
		q.cond.Wait()
	}
	items := q.items.Load()
	q.items.Store(items[1:])
	q.cond.Signal() // meant for a producer
	q.mu.Unlock()
	return items[0]
}
```

The code looks right and usually works. The problem is that `Signal` wakes one waiter and doesn't care which. A consumer's signal, meant for a waiting producer, can wake another consumer instead. That consumer finds the queue still empty and goes back to sleep, and the wakeup is lost.

With one producer, two consumers and capacity 1, the checker finds the schedule where everyone ends up asleep:

```
tla: deadlock: no goroutine can make progress
shortest schedule: 34 steps (1257 states explored)
  main is blocked at boundedqueue.go:85: wait for waitgroup#1
  g1 is blocked at boundedqueue.go:38: be woken on changed
  g3 is blocked at boundedqueue.go:48: be woken on changed
```

A 34-step schedule is hard to find by reading the code, and a stress test can run for a long time before it happens to hit it. With `Broadcast` the model passes: 1,871 states, none stuck.

## Dining philosophers

[`examples/philosophers`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/philosophers)

Each philosopher locks the fork on the left, then the one on the right. Six steps in, each of the three holds one fork and waits for the next:

```
  4  phil0  lock fork0              philosophers.go:31
       fork0 = locked by phil0
  5  phil1  lock fork1              philosophers.go:31
       fork1 = locked by phil1
  6  phil2  lock fork2              philosophers.go:31
       fork2 = locked by phil2
```

The fix is the standard one: always take the lower-numbered fork first, so the cycle can't form. With that, all 391 states pass.

## Two-phase commit

[`examples/twophase`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/twophase)

A coordinator collects votes from participants over channels. If everyone votes yes, it tells them all to commit; otherwise to abort. `tla.Choose(true, false)` makes each participant's vote a free choice, so every combination of votes is covered.

The property is atomicity, as an [invariant](../properties/#invariants): no participant has committed while another has aborted.

The broken variant has an impatient participant. After voting yes it checks for the decision with a `select` that has a default case, and if nothing has arrived it aborts on its own. The [trace](../traces/#anatomy-of-a-trace) shows the result: the coordinator has two yes votes and commits the other participant.

Once a participant has voted yes it can no longer decide alone. It has to wait for the coordinator, and the fixed variant does.

## Ring buffer (no goroutines)

[`examples/ringbuffer`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/ringbuffer)

A fixed-size queue checked against a plain slice. There is one goroutine. The model uses `tla.Choose` to pick `Push` or `Pop` and the value to push, six times over, so the checker tries every sequence of six calls. The broken `Len` subtracts the read position from the write position, which goes negative once the write position has wrapped: push, push, pop, push. Found in 7 steps.

Use this shape for any type with state and a handful of methods. The search covers every sequence up to the length you pick, and no further.

## Sizes and times

Measured once each on one machine (Intel Xeon 2.1 GHz, Go 1.24). These are here to give a feel for scale, not as a benchmark.

| Model | Result | Distinct states | Time |
| --- | --- | --- | --- |
| lost update, 2 goroutines | assertion fails | 38 | 4 ms |
| two-phase commit, 2 participants | passes | 264 | 23 ms |
| dining philosophers, 3, ordered forks | passes | 391 | 39 ms |
| bounded queue, 1 producer, 2 consumers, `Signal` | deadlock | 1,257 | 105 ms |
| bounded queue, 1 producer, 2 consumers, `Broadcast` | passes | 1,871 | 149 ms |
