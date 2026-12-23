title: What Go it understands
nav: What Go it understands
summary: The Go that gotlaplus check translates, how each part is modelled, and what it refuses.
section: Check Go code
order: 2
---
`gotlaplus check` translates most of the Go language. When it meets something it cannot translate it stops with the file and line and checks nothing:

```
report.go:6:9: cannot translate the call to os.ReadFile
```

It never skips a construct silently.

## Understood

| Go | How it is modelled |
| --- | --- |
| `int` and the sized integer types | Mathematical integers. They do not overflow. |
| `bool` | As in Go. |
| `string` | The sequence of its bytes: indexing, slicing, `<`, and conversion to and from `[]byte` work. `range` visits bytes, which matches Go for ASCII text. |
| `float32`, `float64` | Exact fractions. See [floats](#floats). |
| Structs, arrays | Values, copied on assignment. Embedded structs, pointers and interfaces promote their fields and methods. |
| Slices | Views onto a shared array, as in Go: a slice of a slice, or a slice passed to a function, sees the same elements. `append` writes into the array when there is room and makes a new one, with twice the capacity, when there is not. `copy`, `cap`, `make([]T, n, c)` and `s[a:b:c]` work. |
| Maps | References, as in Go. Keys can be of any comparable type. Writing to a nil map is a panic. `range` tries every order of the keys present when the loop starts. |
| Pointers, `&x`, `new`, `&T{...}` | Pointers into a heap. A nil dereference is a panic. |
| Functions, methods, variadic functions, multiple and named results | Calls with a stack, as in Go. |
| Function values, closures, method values | A closure shares the variables it captures. Calling a nil function is a panic. |
| `defer`, `panic`, `recover` | Deferred calls run last one first and can change named results. A recovered function returns normally. |
| Interfaces, `error`, `any`, type assertions, type switches | An interface value carries its dynamic type. A method call on a nil interface is a panic. |
| Generic functions and types | Each use is translated as its own copy with the type arguments filled in. |
| `go f(x)`, `go func() { ... }()` | A new goroutine. |
| Loop variables | One per iteration, as Go 1.22 specifies. |
| Channels, `make(chan T, n)`, send, receive, `close`, `range` | Buffered and unbuffered. Send on a closed channel and closing twice are panics. |
| `select`, with or without `default` | Any ready case can be taken. |
| `time.After`, `time.NewTimer`, `time.AfterFunc`, `time.NewTicker`, `time.Tick`, `Stop`, `Reset` | A timeout, timer or ticker can fire at any moment. |
| `sync.Mutex`, `sync.RWMutex`, `RLocker`, `sync.Locker` | A waiting writer blocks new readers, as in Go. |
| `sync.WaitGroup`, `sync.Once`, `sync.Cond` | `Signal` wakes any one waiter. A negative counter is a panic. An `Add` that starts from zero while another goroutine is in `Wait` is reported as a data race, as Go's race detector does. |
| `sync/atomic` | The functions on `int32`, `int64`, `uint32` and `uint64`, and `atomic.Int32`, `Int64`, `Uint32`, `Uint64`, `Bool`, `Value` and `Pointer[T]`. Each operation is one step. |
| `len(ch)`, `cap(ch)` | The number of values waiting in a channel, and its size. |
| `context` | `Background`, `TODO`, `WithCancel`, `WithTimeout`, `WithValue`, `Done`, `Err`, `Value`. A deadline can pass at any moment. |
| `errors` | `New`, `Is`, `As`, `Unwrap`. Errors compare by identity, as in Go. |
| `fmt.Sprintf`, `fmt.Errorf` | The verbs `%d %s %v %t %q %w` on integers, strings, booleans, errors and types with a `String` method. |
| `strings` | `Contains`, `Index`, `HasPrefix`, `HasSuffix`, `Split`, `Join`, `Fields`, `Trim*`, `Replace`, `ToUpper`, `ToLower`, `Repeat`, `Count`, `Compare`, `EqualFold`, `Builder`. |
| `strconv` | `Itoa`, `Atoi`, `FormatBool`, `ParseBool`, `Quote`. A parse error is `strconv.ErrSyntax`. |
| `bytes` | `Equal`, `Index`, `Contains`, `HasPrefix`, `HasSuffix`, `TrimSpace`, `ToUpper`, `ToLower`, `Join`, `Buffer`. |
| `sort`, `slices` | `sort.Ints`, `sort.Strings`, `sort.Sort`, `sort.Stable`, `sort.Slice`, `slices.Sort`, `SortFunc`, `Reverse`, `Contains`, `Index`, `Equal`, `Max`, `Min`, `IsSorted`. |
| `if`, `for`, `range`, `switch` with `fallthrough`, labels, `break`, `continue`, `goto` | As in Go. |
| `math/rand.Intn(n)` | Any of `0` to `n-1`: every value is tried. |
| `fmt.Println` and friends, `log.Print*`, `time.Sleep` | Ignored. |
| Other packages of your module | Followed and translated like the file you gave. |

## Cannot be translated

- **The outside world**: the network, files, databases, the operating system, the real clock. TLC checks a program by revisiting its states, and a real request cannot be taken back. Replace the call with a small function that can succeed or fail, for example with `rand.Intn(2)`.
- **cgo, `unsafe`, reflection and assembly.** `sort.Slice` is the one exception: it is translated without reflection.
- **Floating point as the hardware does it**, and the `math` package.
- **Integer overflow.** TLC also stops if a number outgrows 32 bits.

## Not translated yet

- The rest of the standard library. gotlaplus has its own versions of `bytes`, `context`, `errors`, `slices`, `sort`, `strconv`, `strings`, `sync/atomic` and `time`, each covering the functions listed above. A call to anything else is refused, and a name one of these packages lacks shows up as "undefined".
- `errors.Join`, and `time.Now`, `time.Since` and the methods of `time.Time`, since there is no clock.

If your code calls something that is refused, replace the call with a few lines of your own, or write the model with the [Go library](../getting-started/), which runs real Go.

## Which steps can interleave

A statement that reads or writes memory another goroutine can reach, or that uses a lock, a `WaitGroup`, a `Once`, a `Cond` or a channel, is a point where another goroutine can run. Everything else, such as arithmetic on local variables, runs straight through.

A read and a write of shared memory are always separate steps. `count++` on a shared `count` is a read followed by a write, and another goroutine can run in between. That is how lost updates are found.

## Data races

In every state gotlaplus looks at what each goroutine will do next. If two of them are about to touch the same memory and at least one is a write, that is reported as a data race: both steps could happen now, so nothing orders them.

"The same memory" is a variable, a struct field, an array element, an element of the array a slice points into, or a whole map: Go maps are not safe for concurrent use even on different keys. Two goroutines writing different fields of one struct, or different elements of one slice, do not race. Two slices of one array race if they reach the same element. Mixing a `sync/atomic` operation with a plain read or write of the same variable is a race.

## Floats

TLA+ has only integers, so a `float64` is an exact fraction kept in lowest terms. Arithmetic and comparisons are exact: `0.1 + 0.2 == 0.3` is true here and false on real hardware. There is no rounding, no infinity and no NaN, and dividing by zero is reported as a panic. A check that depends on rounding error will not see it.

## What is modelled differently from Go

- **Time.** There is no clock. A timeout or a deadline can fire at any moment and a sleep takes no time. Durations keep their order but not their size: each unit is ten of the one below, so `time.Second` is 10 milliseconds, because TLC's integers are 32 bits wide.
- **Unsigned integers.** They do not wrap around.
- **Program exit.** Goroutines keep running after `main` returns, so that one stuck for ever can be reported as a leak.
- **`recover`.** It stops a panic when called from any function a deferred call runs, not only from the deferred function itself.
- **Slice growth.** When `append` runs out of room the new array has twice the capacity. Go's growth depends on the element size, so code that relies on the exact capacity after an append can behave differently.
- **Garbage.** Arrays and other heap objects are never freed. A package checked by calling its functions for ever can therefore keep reaching new states; limit it with `-calls`.
- **Weak memory.** Every read sees the latest write.
