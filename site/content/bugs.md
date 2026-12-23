title: Real bugs
summary: <!--bugs:count--> concurrency bugs that were reported and fixed in Kubernetes, Docker, etcd, CockroachDB, gRPC and other Go projects, each written as a model that the checker fails before the fix and passes after it.
section: Go library
order: 9
---
The [examples](../examples/) are textbook problems. This page is the other kind of evidence: bugs that real projects shipped, noticed and fixed.

## As plain Go

[`examples/check/realbugs`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/check/realbugs) has the same bugs as ordinary Go programs with no gotlaplus imports, two for each bug:

```sh
gotlaplus check examples/check/realbugs/kubernetes5316/bug     # reports a goroutine leak
gotlaplus check examples/check/realbugs/kubernetes5316/fixed   # passes
```

`gotlaplus check` reports every one of the <!--bugs:count--> before its fix and passes it after, and TLC and the built-in search agree on all of them. 69 are reported as a deadlock, 69 as a data race, 22 as a goroutine leak, 15 as a panic and 1 as a rule that is false.

The rest of this page describes the versions written with the library.

## What was done

For each bug there is a package under [`examples/realbugs`](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/realbugs) with one function, `Model(fixed bool)`. With `fixed` false it is the design as it was before the upstream fix; with `fixed` true the upstream fix is applied. Each package has two tests:

- the checker must find a violation in the buggy model, and
- the fixed model must pass, with every order tried.

All <!--bugs:count--> pairs hold, and CI runs them on every commit.

<!--bugs:projects-->

The shortest failing schedule is about 6 steps on average and 25 at most. Nearly all of the models check in a few milliseconds; the slowest takes about a second and a half.

## What this does and doesn't show

These are **known** bugs. Nothing here was discovered by gotlaplus; the projects found and fixed them years ago. What the collection shows is narrower: when a bug of this kind is in a design, and the design is written down as a model, the checker finds it, and it does not raise a false alarm on the repaired design.

The models are **simplified**. Each keeps the goroutines, locks, channels and ordering that the bug depends on and leaves the rest out, the same way a TLA+ spec would. They were written from the upstream fix commits and pull requests. Where a model abstracts something that matters (a timeout treated as "may fire at any moment", a loop cut to two rounds), its doc comment says so.

Some of these bugs are in the projects' **tests** rather than in shipped code: a test that raced with the code under test, or leaked a goroutine. They are real bugs that were really fixed, but they are a different thing from a production deadlock. Follow the upstream link on a row to see which it was.

Three kinds of result appear:

- **deadlock** and **goroutine leak**: some goroutine can never finish. The checker reports these without being told what to look for.
- **data race**: two unsynchronised accesses to the same memory can overlap, at least one of them a write. The model marks the accesses, and the checker searches for a schedule where they overlap.
- **assertion failed** and **panic**: an ordering produces a wrong result, a send on a closed channel, a double close, or a nil dereference.

## Where the list comes from

The bugs were collected by two academic studies, which did the hard work of finding and classifying them:

- Tu, Liu, Song and Zhang, *Understanding Real-World Concurrency Bugs in Go*, ASPLOS 2019.
- Yuan et al., *GoBench: A Benchmark Suite of Real-World Go Concurrency Bugs*, CGO 2021.

The studies list more bugs than appear here. A bug was left out when the fix commit didn't say enough to model it without guessing, when it wasn't about goroutine interleaving (an OS thread issue, a 32-bit alignment problem), or when the upstream "fix" turned out not to remove the problem. Duplicates between the two studies are counted once.

## The list

"Steps" is the length of the shortest schedule that reaches the bug.
<!--bugs:table-->
