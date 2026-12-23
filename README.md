# gotlaplus

[![CI](https://github.com/cB-Sigma/gotlaplus/actions/workflows/ci.yml/badge.svg)](https://github.com/cB-Sigma/gotlaplus/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/cB-Sigma/gotlaplus/tla.svg)](https://pkg.go.dev/github.com/cB-Sigma/gotlaplus/tla)

Formally verify Go code with TLA+.

Docs: **https://cb-sigma.github.io/gotlaplus/**

## How it works

1. Run `gotlaplus check counter.go`
2. gotlaplus converts it to TLA+ and TLC checks every state
3. Get any violations, with the Go steps that caused them

Here is `counter.go`. It is ordinary Go and imports nothing from gotlaplus:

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

After row 11, `g1` has read `count` and is about to write it, and `g2` is about
to read it. Nothing orders the two, so one update can be lost.

It also wrote `counter.tla`, which you can read and keep. Each Go statement is
one TLA+ action with its source line above it:

```tla
\* counter.go:13   v := count
main_1_L13(g) ==
    /\ At(g, "main_1_L13")
    /\ LET f == Top(g) IN
       /\ routines' = SetTop(g, [f EXCEPT !.pc = "main_1_L14", !.v = count])
       /\ UNCHANGED <<count, heap, chans>>

\* counter.go:14   count = v + 1
main_1_L14(g) ==
    /\ At(g, "main_1_L14")
    /\ LET f == Top(g) IN
       /\ routines' = SetTop(g, [f EXCEPT !.pc = "main_1_L15"])
       /\ count' = (f.v + 1)
       /\ UNCHANGED <<heap, chans>>
```

Put a `sync.Mutex` around the two lines and run it again:

```
TLC checked all 137 states and found no violation. The built-in search agrees.
```

## Install

Paste this prompt into your coding agent:

```
Read https://cb-sigma.github.io/gotlaplus/llms.txt, then use gotlaplus to formally verify the Go code in this project. Show me each violation it finds with the steps that cause it, and ask before you change any code.
```

Or install it yourself:

```sh
go install github.com/cB-Sigma/gotlaplus/cmd/gotlaplus@latest
```

TLC needs Java. Run `gotlaplus check -download-tlc file.go` once to fetch the
TLA+ tools (release 1.7.4, checksum verified), or point `GOTLA_TLA2TOOLS` at a
`tla2tools.jar` you already have. Without Java, gotlaplus still writes the
TLA+ and checks the code with its built-in search, and says that TLC did not
run.

## What it checks

- **A package with `func main`**: main runs once, under every ordering of its
  goroutines.
- **Any other package**: the exported functions are called in every order,
  with every argument from a small set (`-ints 0,1,2`), by one caller or
  several (`-callers 2`). If the package can keep reaching new states for
  ever, for example because every call appends to a slice, limit the calls
  with `-calls 4`.
- **Rules**: an exported `func() bool` must be true in every state.

A violation is a data race, a panic (yours or a runtime one such as an index
out of range or a send on a closed channel), a deadlock, a goroutine that can
never finish, or a rule that is false.

## What Go it understands

Most of the language:

- `int`, `bool`, `string`, floats, structs (with embedding), arrays, slices,
  maps, pointers
- functions, methods, closures, function values, variadic functions,
  multiple and named results, `defer`, `panic` and `recover`
- interfaces, including `error` and `any`, type assertions and type switches
- generic functions and types
- `go`, channels, `select`, `close`, `range`
- `sync.Mutex`, `RWMutex`, `WaitGroup`, `Once` and `Cond`, `sync/atomic`,
  `context`, `errors`, `strings`, `bytes`, `strconv`, `sort`, `slices`,
  timers and tickers, `fmt.Sprintf` and `fmt.Errorf`
- the other packages of your own module

Anything it cannot translate is refused with the file and line, and nothing is
checked. It never skips a construct silently:

```
report.go:6:9: cannot translate the call to os.ReadFile
```

[The full list](https://cb-sigma.github.io/gotlaplus/go-subset/) says how each
construct is modelled.

## What cannot be translated

Some things have no meaning TLC could check, and gotlaplus will always refuse
them or need you to put a stand-in in their place:

- **The outside world**: the network, files, databases, the operating system,
  the real clock. TLC checks a program by revisiting its states, and a real
  request cannot be taken back. Replace the call with a small function that
  can succeed or fail, for example with `rand.Intn(2)`.
- **cgo, `unsafe`, reflection and assembly.**
- **Floating point as the hardware does it.** TLA+ has only integers, so a
  float is an exact fraction here: no rounding error, no infinity, no NaN.
  `0.1 + 0.2 == 0.3` is true. The `math` package is refused.
- **Integer overflow.** Integers are mathematical integers, and TLC stops if
  one outgrows 32 bits.
- **Whole programs.** TLC visits every state. A few goroutines with a few
  steps each take seconds; a real service has far too many states, so you
  check one piece at a time.

Not translated yet, though it could be: the rest of the standard library.
gotlaplus has its own versions of `bytes`, `context`, `errors`, `slices`,
`sort`, `strconv`, `strings`, `sync/atomic` and `time`, each covering the
common functions; a call to anything else is refused.

## Examples

Each directory under [`examples/check`](examples/check) is a plain Go program
or package, in a broken and a fixed version.

| Example | Bug | gotlaplus check says |
| --- | --- | --- |
| [`counter`](examples/check/counter) | Two goroutines read a counter, then both write it | `data race on count` |
| [`philosophers`](examples/check/philosophers) | Everyone takes the left fork first | `deadlock` |
| [`boundedqueue`](examples/check/boundedqueue) | A blocking queue calls `Signal` where it needs `Broadcast` | `deadlock` |
| [`twophase`](examples/check/twophase) | A participant times out and aborts alone | `invariant: Atomic is false` |
| [`ringbuffer`](examples/check/ringbuffer) | No goroutines. `Len` is wrong after the queue wraps | `invariant: LengthMatches is false` |

Every `-fixed` version passes. TLC and the built-in search agree on all ten,
down to the number of states.

## Real bugs

[`examples/check/realbugs`](examples/check/realbugs) has 176 concurrency bugs
that Kubernetes, Docker, etcd, CockroachDB, gRPC and others found and fixed.
Each is two plain Go programs: the code as it was, which `gotlaplus check`
reports, and the code with the upstream fix, which it passes.

```sh
gotlaplus check examples/check/realbugs/kubernetes5316/bug
gotlaplus check examples/check/realbugs/kubernetes5316/fixed
```

69 are reported as a deadlock, 69 as a data race, 22 as a goroutine leak, 15
as a panic and 1 as a rule that is false.

These are known bugs: gotlaplus did not discover any of them. The programs are
small rewrites of the code around each bug, not the projects' own files.

## The Go library

gotlaplus started as a Go library, and it is still here. You write the model
as a Go test with `tla.Mutex`, `tla.NewChan` and `tla.Go` in place of the real
ones, and `go test` explores it. The model is running Go code, so it can call
any library, at the price of writing the model by hand.

```sh
go get github.com/cB-Sigma/gotlaplus
```

[Library docs](https://cb-sigma.github.io/gotlaplus/getting-started/).
[`examples/realbugs`](examples/realbugs) has the same 176 bugs written as
models with the library.

## Limits

A pass means TLC visited every state the program can reach, with the
arguments and the number of callers you gave, and none broke a rule. It is
not a proof for other sizes, and it is about the program as gotlaplus models
it:

- Slices share their array as in Go. When `append` runs out of room the new
  array has twice the capacity; Go's exact growth differs.
- Strings are bytes. That matches Go for ASCII text; `range` over a string
  visits bytes, not runes.
- `range` over a map tries every order of the keys that were present when the
  loop started.
- There is no clock. A timeout, a timer, a ticker or a `context` deadline can
  fire at any moment, `time.Sleep` does nothing, and `time.Now` is refused.
  Durations keep their order but not their size: `time.Second` is 10
  milliseconds here, because TLC's integers are 32 bits wide.
- An unsigned integer does not wrap around.
- `recover` stops a panic from any function a deferred call runs, not only
  from the deferred function itself.
- Goroutines keep running after `main` returns, so that one stuck for ever is
  reported.
- It checks that nothing bad happens. It does not check that something good
  eventually does, apart from noticing a deadlock.

The translator is new. What backs it: 425 Go programs (the 176 bugs above, each
before and after its fix, and 73 others) that TLC and the built-in search
must agree on (verdict, shortest counterexample, state count), and a
test that damages the generated TLA+ in six ways and requires each to be
noticed. If it gives you a wrong answer, please open an issue with the file.

## How this compares to Gobra

[Gobra](https://github.com/viperproject/gobra) proves properties of annotated
Go code with a solver: memory safety, crash safety, data-race freedom and your
own specifications, for all inputs. gotlaplus proves nothing of that kind. It
searches every state of a small program and shows the shortest failure, with
no annotations. A pass covers that program at that size and no more.

Pick Gobra when you need a guarantee for all inputs and can annotate the code.
Pick gotlaplus when you want to find an ordering bug quickly and see the
steps.

## About

gotlaplus is a project by Abhinav Gautam.

Under the hood, gotlaplus turns each Go statement into a TLA+ action and lets
[TLC](https://github.com/tlaplus/tlaplus) explore every reachable state. A
second, built-in search walks the same actions without Java, and the two must
agree.

The ideas come from CHESS, [Loom](https://github.com/tokio-rs/loom), TLC and
[Stateright](https://github.com/stateright/stateright).
[TLA-ts](https://github.com/aidenybai/tla-ts) did this for TypeScript and is
the reason I started.

## License

MIT
