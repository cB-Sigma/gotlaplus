title: What Go it understands
nav: What Go it understands
summary: The subset of Go that gotlaplus check translates, how each part is modelled, and what it refuses.
section: Check Go code
order: 2
---
`gotlaplus check` translates a subset of Go. When it meets something outside the subset it stops with the file and line and checks nothing:

```
handler.go:9:6: cannot translate the type error
```

It never skips a construct silently.

## Understood

| Go | How it is modelled |
| --- | --- |
| `int` and the sized integer types | Mathematical integers. They do not overflow. |
| `bool`, `string` | As in Go. Strings can be compared and concatenated, not indexed. |
| Structs, arrays | Values, copied on assignment. |
| Slices | Values. `append`, `len`, indexing and `s[a:b]` work, but two slices never share a backing array. |
| Maps with integer, string or boolean keys | References, as in Go. Reads, writes, `v, ok := m[k]`, `delete`, `len`, literals and `make` work. Writing to a nil map is a panic. `range` tries every order of the keys present when the loop starts. |
| Pointers, `&x`, `new`, `&T{...}` | Pointers into a heap. A nil dereference is a panic. |
| Functions, methods, multiple results, named results | Calls with a stack, as in Go. |
| `defer` | Runs when the function returns, last one first. |
| `go f(x)`, `go func() { ... }()` | A new goroutine. A closure shares the variables it captures. |
| Loop variables | One per iteration, as Go 1.22 specifies. |
| Channels, `make(chan T, n)`, send, receive, `close`, `range` | Buffered and unbuffered. Send on a closed channel and closing twice are panics. |
| `select`, with or without `default` | Any ready case can be taken. |
| `<-time.After(d)` as a `select` case | A timeout that can fire at any moment. |
| `sync.Mutex`, `sync.RWMutex` | A waiting writer blocks new readers, as in Go. |
| `sync.WaitGroup`, `sync.Once`, `sync.Cond` | `Signal` wakes any one waiter. A negative counter is a panic. |
| `if`, `for`, `range` over an integer, slice, array or channel, `switch`, labelled `break` and `continue` | As in Go. |
| `panic("...")`, `panic(fmt.Sprintf(...))` | A violation. |
| `math/rand.Intn(n)` | Any of `0` to `n-1`: every value is tried. |
| `fmt.Println` and friends, `log.Print*`, `time.Sleep` | Ignored. |

## Refused

- Maps whose keys are not integers, strings or booleans.
- Interfaces, including `error`, and type switches.
- Function values, and closures other than `go func() { ... }()`, `defer func() { ... }()` and the argument of `sync.Once.Do`.
- Floating-point numbers.
- Generics.
- `recover`, `goto`, `fallthrough`.
- `context`, `sync/atomic`, `sync.Map`, `sync.Pool`, timers and tickers.
- Calls into any package other than the ones listed above.
- Embedded struct fields.

If your code uses one of these, the options today are to write a small file that keeps the goroutines, locks and channels and leaves the rest out, or to write the model with the [Go library](../getting-started/), which runs real Go and has none of these limits.

## Which steps can interleave

A statement that reads or writes memory another goroutine can reach, or that uses a lock, a `WaitGroup`, a `Once`, a `Cond` or a channel, is a point where another goroutine can run. Everything else, such as arithmetic on local variables, runs straight through.

A read and a write of shared memory are always separate steps. `count++` on a shared `count` is a read followed by a write, and another goroutine can run in between. That is how lost updates are found.

## Data races

In every state gotlaplus looks at what each goroutine will do next. If two of them are about to touch the same memory and at least one is a write, that is reported as a data race: both steps could happen now, so nothing orders them.

"The same memory" is a variable, a struct field, an array or slice element, or a whole map: Go maps are not safe for concurrent use even on different keys. Two goroutines writing different fields of one struct, or different elements of one slice, do not race. Reading a slice's length does not race with writing one of its elements.

## What is not modelled

- **Time.** There is no clock. A timeout can fire at any moment and a sleep takes no time.
- **Program exit.** Goroutines keep running after `main` returns, so that one stuck for ever can be reported as a leak.
- **Weak memory.** Every read sees the latest write.
