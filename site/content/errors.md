title: When the checker says no
nav: Errors
summary: The checker refuses models it can't check correctly. These are the messages, what causes them, and what to do.
section: Go library
order: 12
---
If a model checker silently skips part of the state space, its passes mean nothing. So when gotlaplus meets something it can't handle, it stops and reports it. None of the situations below produce a pass.

These come back as `Result.Err`. Under `tla.Check` they fail the test with `tla: cannot check this model: ...`.

## A goroutine the checker doesn't control

```
Var.Store at model_test.go:14 was called from a goroutine the checker does not control.
Start model goroutines with tla.Go (or WaitGroup.Go), not the go statement
```

**Cause.** The model used a plain `go` statement, and that goroutine touched a `tla` object.

If the goroutine is still running when an execution ends without having touched one, the message names the `go` statement instead:

```
the model started a goroutine with the go statement at model_test.go:12, and the checker
cannot schedule it. Start model goroutines with tla.Go (or WaitGroup.Go), not the go statement
```

**Fix.** `tla.Go(f)` instead of `go f()`.

## State the checker can't see

```
goroutine main is about to store out at model_test.go:21, but in another execution it had
seen exactly the same results from its tla operations and did something different. It is
reading state the checker cannot see: most often a plain variable that another goroutine
writes, otherwise map iteration order, time or randomness. ...
```

**Cause.** The checker identifies a state by the contents of the `tla` objects and by what each goroutine has seen through `tla` operations. Here a goroutine saw the same things twice and behaved differently, so something else is feeding into its decisions. The usual culprit looks like this:

```go
result := 0                         // plain variable
wg.Go(func() { result = x.Load() }) // written by one goroutine
wg.Wait()
out.Store(result)                   // read by another
```

That is valid Go, since the `WaitGroup` makes it race-free. But `result` is invisible to the checker, and two states that differ only in `result` would be treated as the same one.

**Fix.** Make it a `tla.Var`, or send it over a `tla.Chan`. If the cause is map iteration, sort the keys. If you wanted a random choice, use `tla.Choose`.

This check fires when the hidden state changes what a goroutine does next. Hidden state that never influences a `tla` operation is harmless and isn't reported.

## A goroutine that never comes back

```
goroutine main did not reach a tla operation within 10s (its last operation was at
model_test.go:12). It is probably blocked on a real channel, sync primitive or sleep,
or looping without any tla operation; model code must use the tla equivalents.
The stuck goroutines have been abandoned
```

**Cause.** A model goroutine is blocked on something real (`<-ch` on an ordinary channel, `sync.Mutex`, `time.Sleep`), or is in a loop that never calls into `tla`.

**Fix.** Use the `tla` equivalents. `tla.Watchdog(d)` changes the timeout.

Go can't kill a goroutine, so the stuck ones are abandoned, and further checks in the same process are refused, since those goroutines could wake up and interfere. Fix the model and rerun.

## A value that can't be part of the state

```
cannot fingerprint a value of kind func (type func()): model state may hold numbers,
strings, bools, structs, arrays, slices, maps and pointers to those, but not funcs,
channels or unsafe pointers
```

**Cause.** A `tla.Var` or `tla.Chan` holds a function, a real channel or an unsafe pointer. The checker has to compare states for equality, and those can't be compared.

**Fix.** Store data that describes the thing (an enum, an id) rather than the thing itself.

## Scheduling inside an invariant

```
Var.Store is a scheduling operation and cannot be used inside an invariant; read state with Load
```

Invariants read state; they can't change it or block. Use `Load` on variables and `Len` on channels.

## The search didn't finish

```
tla: search incomplete: reached the bound of 1000000 states after 1000000 states (depth 41).
Nothing was found, but not every state was explored; shrink the model or raise the bound.
```

**Cause.** The model is bigger than the budget, or it is infinite: a goroutine that loops forever, or a counter that keeps growing, never runs out of new states.

**Fix.** Usually to shrink the model: fewer goroutines, fewer iterations, smaller buffers. Bound every loop. Raise `tla.MaxStates` only if you know the model is finite and just large.

## A replay token that doesn't fit

```
the replay token does not fit this model: step 7 picks transition 2 but only 2 are
enabled there. The model has changed since the token was recorded
```

The model was edited after the token was produced. Run the full check again to get a current token.

## `t.Fatal` inside a model

```
a model goroutine ended the search by calling runtime.Goexit (t.Fatal and t.FailNow do this);
use tla.Assert inside models
```

`t.Fatal` ends the calling goroutine, and inside a model that goroutine belongs to the checker. Use `tla.Assert`.

## Using `tla` outside a model

```
panic: tla: Var.Load used outside a model; call it from the function passed to tla.Check or tla.Run
```

Operations only make sense while a check is running. Constructors such as `tla.NewVar` can be called anywhere, but the object must be used inside the model function.

## TLC mode

| Message starts with | Meaning |
| --- | --- |
| `the TLC backend needs tla2tools.jar` | set `GOTLA_TLA2TOOLS`, or `GOTLA_TLC_DOWNLOAD=1` |
| `the TLC backend needs Java` | install Java or set `GOTLA_JAVA` |
| `this model cannot be exported to TLA+` | the model breaks one of the [extra requirements](../tlc/#extra-requirements-in-tlc-mode); it still checks natively |
| `the engines disagree` | under `CrossCheck`, the two engines reached different results. This would be a bug in gotlaplus; please [report it](https://github.com/cB-Sigma/gotlaplus/issues) with the model |
