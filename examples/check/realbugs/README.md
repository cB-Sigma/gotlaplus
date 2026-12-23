# Real bugs, as plain Go

176 concurrency bugs that open-source Go projects found and fixed, each as two
ordinary Go programs with no gotlaplus imports:

    <name>/bug/main.go     the code as it was: gotlaplus check reports it
    <name>/fixed/main.go   with the upstream fix: gotlaplus check passes it

Run one:

    gotlaplus check examples/check/realbugs/kubernetes5316/bug
    gotlaplus check examples/check/realbugs/kubernetes5316/fixed

Each file's header gives the upstream pull request or commit, what went wrong,
and on its `// want:` line what gotlaplus reports.

| Reported as | Bugs |
| --- | --- |
| deadlock | 69 |
| data race | 69 |
| goroutine leak | 22 |
| panic | 15 |
| a rule that is false | 1 |

Read this before quoting the number:

- These are known bugs. The projects found and fixed them; gotlaplus did not
  discover any of them. The list comes from two studies: Tu, Liu, Song and
  Zhang, *Understanding Real-World Concurrency Bugs in Go* (ASPLOS 2019), and
  Yuan et al., *GoBench* (CGO 2021).
- The programs are small rewrites of the code around each bug, not the
  projects' own files. They keep the goroutines, locks and channels the bug
  depends on, with the upstream names, and leave the rest out.
- Some of the bugs are in the projects' tests rather than in shipped code.

`examples/realbugs` holds the older versions of the same bugs, written as
models with the gotlaplus library.
