# Real bugs

176 concurrency bugs that were reported and fixed in open-source Go projects, each written as a gotlaplus model.

Every package here has the same shape:

```go
// Model returns the model. With fixed false it is the code before the
// upstream fix; with fixed true the fix is applied.
func Model(fixed bool) func()
```

and two tests: `TestBugIsFound` checks that the checker reports a violation in the buggy model, and `TestFixPasses` checks that the fixed model passes an exhaustive search. The package doc comment says what the bug was, links the upstream pull request or commit, and names the kind of bug.

Run them all:

    go test ./examples/realbugs/...

Run one and read its trace:

    go test ./examples/realbugs/kubernetes5316 -v

## Naming

`<project><pull request number>`, or `<project>c<first 7 hex digits of the fix commit>` when the fix was not a numbered pull request.

## Read this before quoting the number

- These are known bugs that the projects found and fixed themselves. Nothing here was discovered by gotlaplus.
- The models are simplified. They keep the goroutines, locks, channels and ordering the bug depends on, and leave everything else out. Where a model relies on an assumption about code outside the fix diff, its doc comment says so.
- Some of the bugs are in tests rather than shipped code.

The bug lists come from Tu, Liu, Song and Zhang, *Understanding Real-World Concurrency Bugs in Go* (ASPLOS 2019) and Yuan et al., *GoBench* (CGO 2021). The models were written from the upstream commits.

## Data races

A data race is not something a model of `tla` operations has by itself, since every `tla` operation is atomic. The models in this directory mark racy memory with [`internal/race`](internal/race): a read or write is two steps, begin and end, and an invariant says no write overlaps another access. The checker then looks for a schedule where they overlap.
