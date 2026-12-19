title: Using it with a coding agent
nav: With a coding agent
summary: Writing the model is the part that takes thought. A coding agent can draft it; the checker keeps the agent honest.
section: Guide
order: 7
---
Model checking splits into two jobs. One is deciding what to model and which properties matter, and writing that down. The other is exploring the state space, which is mechanical and which the checker does. Coding agents are fairly good at the first job when they have the documentation in front of them, and they can't fake the second: either the checker finds a schedule or it doesn't.

## A prompt to start from

```
Read https://cb-sigma.github.io/gotlaplus/llms.txt, then use gotlaplus to model the
concurrent parts of this Go project (goroutines, channels, locks) and check them with
go test. Show me each violation it finds with the steps that cause it, and ask before
you change any code.
```

[`llms.txt`](../llms.txt) is this whole site as one plain-text file.

## What to ask for

A few habits make the results much more useful.

**Ask for a model, not a port.** The agent should pick one concurrent mechanism (a worker pool's shutdown, a cache's invalidation, a connection's close path) and model its goroutines, locks and channels. Business logic that doesn't affect ordering should be left out. A model that mirrors the whole program will be too big to check.

**Ask for the property first.** Before any code: what should always be true? "No item is delivered twice." "After `Close` returns, no goroutine is still running." If the agent can't state it, the model isn't ready.

**Ask it to keep the mapping.** Each model should say, in a comment, which file and functions it stands for. When the checker finds something, you'll want to look at the real code.

**Have it show the trace, then stop.** A violation in the model is a hypothesis about the real code. Sometimes the model is wrong: it left out a lock that exists, or allowed something the real code prevents. Read the trace against the source before anything gets "fixed".

## Reading what comes back

When a check fails, there are three possibilities, and it is worth saying which one you think it is:

1. **A real bug.** The schedule in the trace can happen in the real code.
2. **A modelling error.** The model permits a step the real system doesn't. Fix the model and rerun.
3. **A deliberate simplification biting.** For instance, a timeout modelled as "may fire at any moment" when the real timeout is long. Often still worth knowing: the code is only correct because of timing.

When a check passes, remember [what a pass means](../limits/): the model is correct at that size. Ask the agent what it left out.

When the checker returns an error instead of a verdict, the [errors page](../errors/) says what each one means. Agents tend to hit two of them: using a plain `go` statement, and sharing an ordinary variable between goroutines. Both messages say how to fix it.
