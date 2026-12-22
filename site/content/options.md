title: Options and results
summary: Every option, every environment variable, and the fields of a result.
section: Go library
order: 11
---
The full API with doc comments is on [pkg.go.dev](https://pkg.go.dev/github.com/cB-Sigma/gotlaplus/tla). This page is the short version.

## Entry points

| Function | Use |
| --- | --- |
| `tla.Check(t, model, opts...)` | run the search and fail `t` on a violation, an incomplete search, or a malformed model |
| `tla.Run(model, opts...)` | run the search and return the `*Result` |
| `tla.Replay(t, token, model, opts...)` | run one schedule; fail `t` if it breaks a property |
| `tla.RunReplay(token, model, opts...)` | the same, returning the `*Result` |
| `tla.Export(model, opts...)` | return the model as a TLA+ module and config |

`Check` and `Replay` take a `tla.TB`, which `*testing.T` and `*testing.B` satisfy.

## Options

| Option | Default | Meaning |
| --- | --- | --- |
| `tla.MaxStates(n)` | 1,000,000 | stop after `n` distinct states |
| `tla.MaxDepth(n)` | 10,000 | don't follow schedules longer than `n` steps |
| `tla.IgnoreDeadlock()` | off | don't report deadlock |
| `tla.Watchdog(d)` | 10s | how long a goroutine may run without reaching a `tla` operation before the checker gives up on it |

Hitting `MaxStates` or `MaxDepth` is never silent. The result is marked incomplete, and `tla.Check` fails the test:

```
tla: search incomplete: reached the bound of 50 states after 50 states (depth 49).
Nothing was found, but not every state was explored; shrink the model or raise the bound.
```

The TLC options are listed on the [TLC page](../tlc/#options).

## Environment variables

| Variable | Effect |
| --- | --- |
| `GOTLA_REPLAY=<token>` | `tla.Check` runs only this schedule |
| `GOTLA_BACKEND=native\|tlc\|both` | engine for checks that don't choose one |
| `GOTLA_TLA2TOOLS=<path>` | where `tla2tools.jar` is |
| `GOTLA_TLC_DOWNLOAD=1` | allow downloading `tla2tools.jar` into the cache directory |
| `GOTLA_JAVA=<path>` | Java binary to use |
| `GOTLA_TLA_DIR=<dir>` | keep generated TLA+ files here |

## Result

```go
type Result struct {
	States      int           // distinct states visited
	Transitions int           // model executions it took
	Depth       int           // longest schedule explored
	Complete    bool          // every reachable state was visited
	Truncated   string        // which bound stopped the search, if one did
	Violation   *Violation    // nil if no property broke
	Err         error         // the model itself is malformed; no verdict
	Elapsed     time.Duration
	Backend     string        // "native", "tlc" or "native+tlc"
	TLC         *TLCRun       // TLC's counts and output, when it ran
}
```

`res.OK()` is true only when the search was complete, nothing was violated and there was no error.

The three failure modes are deliberately separate. `Violation` means the model is fine and a property doesn't hold. `Err` means the checker can't give a verdict on this model at all; see [When the checker says no](../errors/). `!Complete` with neither means the search ran out of budget.

## Violation

```go
type Violation struct {
	Kind     ViolationKind // InvariantViolated, AssertionFailed, Deadlock, Panic
	Name     string        // the invariant's name
	Message  string        // the assertion or panic message
	Location string        // where the assertion was
	Stack    string        // the panicking goroutine's stack
	Blocked  []string      // for a deadlock: what each goroutine was waiting for
	Trace    []Step
	Replay   string        // the replay token
}
```

`v.Headline()` is the one-line summary and `v.Format(res)` the full text with the trace.
