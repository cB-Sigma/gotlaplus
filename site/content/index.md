title: gotlaplus
summary: Formally verify Go code with TLA+.
order: 0
---
## Examples

Plain Go programs in [`examples/check`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/check), each in a broken and a fixed version.

<ul class="bugs">
<li><b>counter</b> <small>data race on count</small><p>Two goroutines read a counter, then both write it.</p></li>
<li><b>philosophers</b> <small>deadlock</small><p>Everyone picks up the left fork first.</p></li>
<li><b>boundedqueue</b> <small>deadlock</small><p>A blocking queue calls <code>Signal</code> where it needs <code>Broadcast</code>.</p></li>
<li><b>twophase</b> <small>invariant: Atomic is false</small><p>A participant in a two-phase commit times out and aborts on its own.</p></li>
<li><b>ringbuffer</b> <small>invariant: LengthMatches is false</small><p>No goroutines. A queue whose length is wrong once it wraps around.</p></li>
</ul>

## Docs

| Page | Covers |
| --- | --- |
| [Check a Go file](check/) | Install, one run, its violation and the fix |
| [What Go it understands](go-subset/) | What is translated, and what cannot be |
| [With a coding agent](agents/) | The prompt and what to ask for |
| [What a pass means](limits/) | What is checked and what isn't |
| [The Go library](getting-started/) | Writing a model by hand as a Go test |
| [Real bugs](bugs/) | <!--bugs:count--> known bugs, each reported before its fix and passed after |

## About

gotlaplus is a project by Abhinav Gautam.

Under the hood, gotlaplus turns each Go statement into a TLA+ action and lets [TLC](https://github.com/tlaplus/tlaplus) explore every reachable state. A second, built-in search walks the same actions without Java, and the two must agree. CI holds them to that on 68 programs.

Inspired by [TLA-ts](https://tla-ts.com).
