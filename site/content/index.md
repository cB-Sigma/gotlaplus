title: gotlaplus
summary: Formally verify Go code.
order: 0
---
## Bugs reproduced <span class="count"><!--bugs:count--></span>

gotlaplus reproduces these bugs. The projects had already found and fixed them.

<ul class="bugs">
<li><b>Kubernetes</b> <small>2 steps</small><p>A request that timed out left its worker goroutine blocked forever on an unbuffered channel.</p></li>
<li><b>etcd</b> <small>12 steps</small><p>Assigning a token sent on a channel while holding a mutex the receiver needed.</p></li>
<li><b>Docker</b> <small>5 steps</small><p>Two <code>DeleteDevice</code> calls took the device lock and the global lock in opposite orders.</p></li>
</ul>

[View 173 more bugs](bugs/)

## Docs

| Page | Covers |
| --- | --- |
| [Getting started](getting-started/) | One test, its failure and the fix |
| [Writing models](writing-models/) | Mutexes, channels, `select`, `Choose` |
| [Properties](properties/) | `Assert`, `Invariant`, deadlock |
| [Traces and replay](traces/) | Reading the steps and rerunning them |
| [Examples](examples/) | Five small tests, broken and fixed |
| [TLC](tlc/) | Exporting to TLA+ and checking with TLC |
| [Options](options/) | Every option and result field |
| [Errors](errors/) | What the checker refuses, and why |
| [What a pass means](limits/) | What is checked and what isn't |

## About

gotlaplus is a project by Abhinav Gautam.

Under the hood, each goroutine in the test runs one step at a time, and the checker tries every order of those steps. It can also export the test to TLA+ and check it with [TLC](tlc/). CI runs 36 models through both and requires the same result.

Inspired by [TLA-ts](https://tla-ts.com).
