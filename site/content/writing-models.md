title: Writing models
nav: Writing models
summary: The primitives available inside a model, and the three rules a model has to follow.
section: Go library
order: 5
---
A model should read like the Go you'd write anyway. Each primitive below behaves like its standard-library counterpart; the difference is that every operation is a point where the checker may switch to another goroutine.

| In Go | In a model |
| --- | --- |
| `go f()` | `tla.Go(f)`, `tla.GoNamed("worker", f)` |
| `make(chan T, n)` | `tla.NewChan[T]("name", n)` |
| `ch <- v`, `<-ch`, `close(ch)` | `ch.Send(v)`, `ch.Recv()`, `ch.Close()` |
| `for v := range ch` | `for v := range ch.All()` |
| `select` | `tla.Select(...)` |
| `sync.Mutex`, `sync.RWMutex` | `tla.Mutex`, `tla.RWMutex` |
| `sync.WaitGroup`, `sync.Once`, `sync.Cond` | `tla.WaitGroup`, `tla.Once`, `tla.Cond` |
| a shared variable, `atomic.Int64` and friends | `tla.Var[T]` |
| something the outside world decides | `tla.Choose(a, b, c)` |

## Goroutines

```go
tla.Go(func() { ... })
tla.GoNamed("coordinator", func() { ... })
```

Names show up in traces. Unnamed goroutines are called `g1`, `g2` and so on, in the order their parent started them. `wg.Go(f)` on a `tla.WaitGroup` does `Add(1)`, starts the goroutine and calls `Done` when it returns.

## Shared variables

```go
count := tla.NewVar("count", 0)

v := count.Load()
count.Store(v + 1)
count.Update(func(v int) int { return v + 1 }) // one atomic step
count.CompareAndSwap(0, 1)
```

`Load`, `Store`, `Update` and `CompareAndSwap` are each one atomic step. A `Load` followed by a `Store` is two steps, and another goroutine can run in between, which is exactly how an unprotected `count++` behaves.

A `Var` can hold any value built from numbers, strings, booleans, structs, arrays, slices, maps and pointers to those. Values are copied in and out, so changing a slice you loaded doesn't change the model's state until you store it back.

## Channels

```go
ch := tla.NewChan[int]("jobs", 2) // buffered, capacity 2
ch.Send(1)
v, ok := ch.Recv() // ok is false once the channel is closed and empty
ch.Close()

for v := range ch.All() { ... }
```

Capacity 0 is an unbuffered channel: a send and its matching receive happen together as one step. Sending on a closed channel or closing twice panics, as in Go, and the checker reports the panic with a trace.

## Select

```go
tla.Select(
	jobs.OnRecv(func(j Job, ok bool) { ... }),
	results.OnSend(r, func() { ... }),
	tla.Default(func() { ... }),
)
```

When more than one case can proceed, Go picks one at random; the checker tries each of them. `Default` runs when no case is ready. `Select` returns the index of the case that ran.

A `Default` case is also the simplest way to model a timeout: "the reply was not there when I looked".

## Locks and friends

```go
var mu tla.Mutex   // zero value is ready to use
var rw tla.RWMutex
var wg tla.WaitGroup
var once tla.Once

cond := tla.NewCond("notEmpty", &mu)
```

All of these work as zero values, like the ones in `sync`. Each also has a constructor (`tla.NewMutex("fork0")`) that gives it a name for traces; unnamed ones appear as `mutex#1`, `waitgroup#2`.

`Cond.Signal` wakes one waiter, and `sync.Cond` doesn't promise which, so the checker tries every waiter. That is how the [bounded queue example](../examples/#bounded-queue) finds its deadlock.

`RWMutex` gives a waiting writer priority over new readers, as `sync.RWMutex` does.

## Choices the environment makes

```go
if tla.Choose(true, false) {
	// the participant votes yes
} else {
	// it votes no
}
```

`tla.Choose` returns one of its arguments, and the checker explores every one. Use it for anything that isn't up to your code: which request arrives, whether a message is dropped, whether a node crashes here.

## Marking a step

```go
tla.Yield("flushed to disk")
```

`Yield` does nothing except let other goroutines run at that point. It is useful when the real system does something non-atomic that your model otherwise treats as one step.

## Three rules

**Shared data goes through `tla` types.** The checker tracks the state of `tla` objects and nothing else. If one goroutine writes a plain Go variable and another reads it, the checker can't see that, and you'll get an error telling you so as soon as it changes what a goroutine does. Local variables that only one goroutine touches are fine.

**Start goroutines with `tla.Go`.** A plain `go` statement creates a goroutine the scheduler doesn't control. The first time such a goroutine touches a `tla` object, the check stops with an error pointing at the line.

**Be deterministic.** Given the same schedule, the model must do the same thing. That rules out ranging over a map to decide what to do, reading the clock, and `math/rand`. When you want nondeterminism, say so with `tla.Choose`, and the checker will cover every branch.

[When the checker says no](../errors/) lists the exact messages you'll see if a model breaks one of these.
