title: Check a Go file
nav: Check a Go file
summary: Install the command, run it on a file, read the violation, fix it.
section: Check Go code
order: 1
---
## Install

```sh
go install github.com/cB-Sigma/gotlaplus/cmd/gotlaplus@latest
```

You need Go 1.23 or newer. To check with TLC you also need Java, and the TLA+ tools, which gotlaplus fetches once if you ask:

```sh
gotlaplus check -download-tlc counter.go
```

That downloads release 1.7.4 of `tla2tools.jar` into your cache directory and verifies its checksum. If you already have the jar, set `GOTLA_TLA2TOOLS` to its path instead.

Without Java, gotlaplus still writes the TLA+ and checks the code with its built-in search. It says so in its output.

## Run it

Save this as `counter.go`. It is ordinary Go.

```go
package main

import "sync"

var count int

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v := count
			count = v + 1
		}()
	}
	wg.Wait()
	if count != 2 {
		panic("lost update")
	}
}
```

```
$ gotlaplus check counter.go
data race on count: g1 writes at counter.go:14 while g2 reads at counter.go:13
  g1 is about to run counter.go:14  count = v + 1
  g2 is about to run counter.go:13  v := count

    1  main  counter.go:8   var wg sync.WaitGroup
    2  main  counter.go:9   for i := 0; i < 2; i++ {
    3  main  counter.go:10  wg.Add(1)
    4  main  counter.go:11  go func() {  // start g1
    5  main  counter.go:9   for i := 0; i < 2; i++ {
    6  g1    counter.go:12  defer wg.Done()
    7  main  counter.go:10  wg.Add(1)
    8  main  counter.go:11  go func() {  // start g2
    9  main  counter.go:9   for i := 0; i < 2; i++ {
   10  g2    counter.go:12  defer wg.Done()
   11  g1    counter.go:13  v := count

Wrote counter.tla and counter.cfg.
TLC found a violation of NoDataRace after 14 steps of the TLA+ model. The built-in search agrees.
```

Each row is one goroutine running one line. After row 11, `g1` has read `count` and is about to write it, while `g2` is about to read it. Both can go next and nothing orders them: that is a data race, and it is how an update gets lost.

The exit status is 1 when there is a violation, 0 when there is none, and 2 when the file could not be checked.

## Fix it

Hold a mutex across the read and the write:

```go
var mu sync.Mutex

go func() {
	defer wg.Done()
	mu.Lock()
	v := count
	count = v + 1
	mu.Unlock()
}()
```

```
$ gotlaplus check counter.go
Wrote counter.tla and counter.cfg.
TLC checked all 137 states and found no violation. The built-in search agrees.
```

## The TLA+ file

`counter.tla` is written next to the Go file (or into the directory you give with `-o`). Every Go statement is one action, with its source line above it:

```
\* counter.go:13   v := count
main_1_L13(g) ==
    /\ At(g, "main_1_L13")
    /\ LET f == Top(g) IN
       /\ routines' = SetTop(g, [f EXCEPT !.pc = "main_1_L14", !.v = count])
       /\ UNCHANGED <<count, heap, chans>>
```

`g` is the goroutine, `f` is its current stack frame, and `count` is the Go variable of that name. You can open the module in the TLA+ Toolbox or run TLC on it yourself; `counter.cfg` is the configuration it needs.

## Two kinds of file

**A package with `func main`** is run once. gotlaplus tries every order in which its goroutines can take their steps.

**Any other package** has no starting point, so gotlaplus calls its exported functions: in every order, with every argument from a small set of values. [`examples/check/ringbuffer`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/check/ringbuffer) is checked this way. Two flags control it:

| Flag | Meaning | Default |
| --- | --- | --- |
| `-ints 0,1,2` | the values an `int` parameter takes | `0,1,2` |
| `-callers 2` | how many goroutines call the functions at the same time | `1` |
| `-calls 4` | how many calls each caller makes before it stops | no limit |

A `bool` parameter takes both values and a `string` parameter takes `"a"` and `"b"`.

Without `-calls` the search ends when no call leads to a state it has not seen. A package that allocates on every call, for example by appending to a slice, never gets there; gotlaplus then reports that it did not finish, which is not a pass, and `-calls` gives it an end.

## Rules

An exported function of type `func() bool` is a rule that must always be true:

```go
// Atomic says no participant commits while another aborts.
func Atomic() bool {
	return !((states[0] == "committed" || states[1] == "committed") &&
		(states[0] == "aborted" || states[1] == "aborted"))
}
```

A rule must be a single `return` of an expression over package-level variables. In a package with `main` it is checked in every state. In a package without one it is checked between calls, not in the middle of one.

## What counts as a violation

- A **data race**: two goroutines are about to touch the same variable, at least one of them writing, and either could go first. No lock, channel or `WaitGroup` orders them. Turn this off with `-race=false`.
- A **panic**: your own `panic(...)`, or one Go would raise, such as an index out of range, a nil pointer dereference, a send on a closed channel or unlocking an unlocked mutex.
- A **deadlock**: `main` has not finished and no goroutine can move.
- A **goroutine leak**: `main` has returned and some goroutine can never finish.
- A **rule** that is false.

## Flags

| Flag | Meaning |
| --- | --- |
| `-engine tlc` | TLC decides. Fails if Java or the jar is missing. |
| `-engine go` | The built-in search decides. No Java needed. |
| `-engine both` | Both run and must agree. |
| `-engine auto` | The default: both when TLC is available, otherwise the built-in search with a note. |
| `-o dir` | Where to write the `.tla` and `.cfg` files. |
| `-tlc-jar path` | The `tla2tools.jar` to use. |
| `-download-tlc` | Fetch the TLA+ tools if no jar is found. |
| `-race=false` | Do not report data races. |
| `-max-states n` | Stop the built-in search after `n` states. A search that stops early is reported as not finished, never as a pass. |

## When TLC and the built-in search disagree

They never should. gotlaplus checks the verdict, the length of the shortest counterexample and, for a pass, the number of states. If any differ it prints an error instead of a result. That is a bug in gotlaplus; please [open an issue](https://github.com/cB-Sigma/gotlaplus/issues) with the Go file.

Next: [what Go it understands](../go-subset/).
