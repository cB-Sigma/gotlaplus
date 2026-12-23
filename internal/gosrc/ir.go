// Package gosrc translates ordinary Go source into a small intermediate
// form, checks that form with a built-in explicit-state search, and writes
// it out as a TLA+ module that TLC can check.
//
// The intermediate form is the single definition of what the Go code means.
// Both back ends walk it instruction by instruction, so the built-in search
// and TLC explore the same states.
package gosrc

import (
	"fmt"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// Value is a model value: int, bool, string, Seq, Rec, Ptr or Chan.
// Values are immutable; an update builds a new one.
type Value any

// Seq is an array or slice. Slices are values here: two slices never share
// a backing array.
type Seq []Value

// Rec is a struct value, with fields in declaration order.
type Rec struct {
	Keys []string
	Vals []Value
}

// Ptr points into the heap: the object ID plus the fields and indexes that
// lead to the pointee inside it. The zero Ptr is nil.
type Ptr struct {
	ID   string
	Path []any // string field names and int indexes
}

// Chan is a channel reference. The zero Chan is the nil channel.
type Chan struct{ ID string }

// MapVal is the contents of a Go map, with keys in a canonical order. A map
// variable holds a Ptr to a heap object whose value is a MapVal.
type MapVal struct{ Keys, Vals []Value }

// SetVal is a set of values in a canonical order. Go has no sets; the
// translator uses one for the keys a range over a map has still to visit.
type SetVal []Value

func keyOf(v Value) string {
	var b strings.Builder
	encode(&b, v)
	return b.String()
}

func (m MapVal) find(k Value) int {
	want := keyOf(k)
	for i, key := range m.Keys {
		if keyOf(key) == want {
			return i
		}
	}
	return -1
}

func (m MapVal) with(k, v Value) MapVal {
	out := MapVal{Keys: append([]Value(nil), m.Keys...), Vals: append([]Value(nil), m.Vals...)}
	if i := m.find(k); i >= 0 {
		out.Vals[i] = v
		return out
	}
	out.Keys, out.Vals = append(out.Keys, k), append(out.Vals, v)
	idx := make([]int, len(out.Keys))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return keyOf(out.Keys[idx[a]]) < keyOf(out.Keys[idx[b]]) })
	sorted := MapVal{}
	for _, i := range idx {
		sorted.Keys, sorted.Vals = append(sorted.Keys, out.Keys[i]), append(sorted.Vals, out.Vals[i])
	}
	return sorted
}

func (m MapVal) without(k Value) MapVal {
	i := m.find(k)
	if i < 0 {
		return m
	}
	return MapVal{Keys: append(append([]Value(nil), m.Keys[:i]...), m.Keys[i+1:]...), Vals: append(append([]Value(nil), m.Vals[:i]...), m.Vals[i+1:]...)}
}

// GID is a goroutine's ID held as a value, as in a Cond's list of waiters.
type GID string

func (r Rec) get(k string) Value {
	for i, key := range r.Keys {
		if key == k {
			return r.Vals[i]
		}
	}
	panic(runtimeError("no field " + k))
}

func (r Rec) with(k string, v Value) Rec {
	out := Rec{Keys: r.Keys, Vals: append([]Value(nil), r.Vals...)}
	for i, key := range r.Keys {
		if key == k {
			out.Vals[i] = v
			return out
		}
	}
	panic(runtimeError("no field " + k))
}

// encode writes a canonical form of v, used to recognise equal states.
func encode(b *strings.Builder, v Value) {
	switch v := v.(type) {
	case int:
		b.WriteString(strconv.Itoa(v))
	case bool:
		if v {
			b.WriteByte('T')
		} else {
			b.WriteByte('F')
		}
	case string:
		b.WriteString(strconv.Quote(v))
	case Seq:
		b.WriteByte('[')
		for _, e := range v {
			encode(b, e)
			b.WriteByte(',')
		}
		b.WriteByte(']')
	case Rec:
		b.WriteByte('{')
		for _, e := range v.Vals {
			encode(b, e)
			b.WriteByte(',')
		}
		b.WriteByte('}')
	case Ptr:
		b.WriteByte('&')
		b.WriteString(v.ID)
		for _, p := range v.Path {
			fmt.Fprintf(b, "/%v", p)
		}
		b.WriteByte(';')
	case MapVal:
		b.WriteString("M{")
		for i, k := range v.Keys {
			encode(b, k)
			b.WriteByte(':')
			encode(b, v.Vals[i])
			b.WriteByte(',')
		}
		b.WriteByte('}')
	case SetVal:
		b.WriteString("S[")
		for _, e := range v {
			encode(b, e)
			b.WriteByte(',')
		}
		b.WriteByte(']')
	case GID:
		b.WriteString("g")
		b.WriteString(string(v))
		b.WriteByte(';')
	case Chan:
		b.WriteString("ch")
		b.WriteString(v.ID)
		b.WriteByte(';')
	default:
		panic(fmt.Sprintf("gosrc: cannot encode %T", v))
	}
}

func valuesEqual(a, b Value) bool {
	var x, y strings.Builder
	encode(&x, a)
	encode(&y, b)
	return x.String() == y.String()
}

// Expr is a pure expression over the current frame's locals. It never reads
// shared memory; a Load instruction does that first. The exception is Read,
// which appears only in invariants.
type Expr interface{}

type (
	Const struct{ V Value }
	Local struct{ Name string }
	Bin   struct {
		Op   string // + - * / % == != < <= > >= && || and "++" for strings
		X, Y Expr
	}
	Un struct {
		Op string // ! -
		X  Expr
	}
	Field struct {
		X    Expr
		Name string
	}
	Index  struct{ X, I Expr }
	Len    struct{ X Expr }
	Append struct {
		X     Expr
		Elems []Expr
	}
	// Concat joins two sequences: append(a, b...).
	Concat struct{ X, Y Expr }
	Slice  struct{ X, Lo, Hi Expr } // Lo or Hi may be nil
	MkRec  struct {
		Keys []string
		Vals []Expr
	}
	MkSeq struct{ Elems []Expr }
	// Repeat is a sequence of N copies of V: make([]T, n) or an array's zero.
	Repeat struct{ N, V Expr }
	// With is X with the element at Path replaced by V.
	With struct {
		X    Expr
		Path []PathElem
		V    Expr
	}
	// PtrAdd extends a pointer with more path: &p.f, &p[i].
	PtrAdd struct {
		X    Expr
		Path []PathElem
	}
	// Sprintf is a formatted message. Only panic takes one.
	Sprintf struct {
		Format string
		Args   []Expr
		Kinds  []byte // per argument: i, s or b; nil for a panic-only message
	}
	// StrLit is a string constant. A Go string is a sequence of bytes.
	StrLit struct{ S string }
	// Cond is C ? A : B.
	Cond struct{ C, A, B Expr }
	// Read is a direct read of shared memory, allowed in invariants only.
	Read struct{ Loc *Loc }
	// MkMap is the contents of a new map.
	MkMap struct{ Keys, Vals []Expr }
	// SetEmpty reports whether a set has no elements.
	SetEmpty struct{ X Expr }
	// SetWithout is the set X with E removed.
	SetWithout struct{ X, E Expr }
)

// PathElem selects a field, an index, or an entry of a map.
type PathElem struct {
	Field  string
	Index  Expr   // an array or slice index
	Key    Expr   // a map key
	Zero   Value  // what a missing map key reads as
	Pseudo string // "len" or "keys" of a map
	Raw    bool   // an index that has already been checked against a slice's length
}

type LocKind int

const (
	LGlobal LocKind = iota // a package-level variable
	LLocal                 // a variable of the current frame
	LPtr                   // through a pointer
)

// Loc names a place in memory.
type Loc struct {
	Kind LocKind
	Name string // LGlobal, LLocal
	Ptr  Expr   // LPtr
	Path []PathElem
	// Header marks a read of a slice's length only. It does not conflict
	// with a write to one of the slice's elements.
	Header bool
	// Map marks an access to a map. The whole map counts as one piece of
	// memory: Go maps are not safe for concurrent use even on different keys.
	Map bool
}

func (l *Loc) shared() bool { return l.Kind != LLocal }

type Op int

const (
	OpAssign     Op = iota // Dst = X
	OpLoad                 // Dst = *Loc
	OpStore                // *Loc = X
	OpJump                 // goto Next
	OpIf                   // if X goto Next else goto Else
	OpCall                 // Rets = Fn(Args)
	OpRet                  // return Args
	OpGo                   // go Fn(Args)
	OpDefer                // defer Fn(Args)
	OpNew                  // Dst = pointer to a new heap object holding X
	OpMakeChan             // Dst = make(chan, X)
	OpPanic                // panic(X)
	OpChoose               // Dst = any of 0..X-1
	OpPick                 // call any of Alts (API mode)
	OpResults              // Rets = the results of the call that just returned
	OpDelete               // delete the map entry at Loc
	OpArm                  // Dst = whether the timer channel X was armed; then arm or disarm it
	OpChanLen              // Dst = len(X) or cap(X) of a channel
	OpSeg                  // Dst = the elements of the slice X, as a sequence
	OpAppend               // Dst = append(X, Args...) or append(X, Y...)
	OpCopy                 // Dst = copy(X, Y)
	OpRecover              // Dst = the value of the panic in progress, which it stops
	OpExit                 // leave the function with results Args, after its deferred calls
	OpChooseFrom           // Dst = any element of the set X

	OpLock
	OpUnlock
	OpRLock
	OpRUnlock
	OpWLockWant // announce a writer, so new readers wait
	OpWgAdd     // Loc += X
	OpWgWait
	OpCondWait1 // unlock and join the waiters
	OpCondWait2 // wait to be signalled
	OpSignal
	OpBroadcast
	OpOnceEnter // Dst = whether this caller runs the function
	OpOnceLeave
	OpClose  // close(X)
	OpSelect // send, receive and select
)

// SelCase is one communication of a select. A plain send or receive is a
// select with one case.
type SelCase struct {
	Send    bool
	Ch      Expr
	Val     Expr   // value to send
	Dst, Ok string // where a receive puts its results; may be empty
	Zero    Value  // what a receive from a closed channel yields
	Timeout bool   // <-time.After(...): may fire at any time
	Next    int
}

// Alt is one way to call an action in API mode.
type Alt struct {
	Fn   string
	Args []Value
	Show string // how a trace prints the call
}

// Guard is a condition that must hold for the instruction to run; when it
// is false the goroutine panics with Msg.
type Guard struct {
	Cond Expr
	Msg  string
}

type Instr struct {
	Op     Op
	Label  string
	Pos    token.Position
	Src    string // the Go source line, for comments and traces
	Next   int    // index of the instruction that follows
	Else   int    // OpIf: the false branch; OpSelect: the default branch, or -1
	Dst    string
	Ok     string // OpLoad of a map entry: whether the key was present
	X      Expr
	Y      Expr  // OpAppend, OpCopy: the source
	Zero   Value // OpAppend: what spare capacity is filled with
	Loc    *Loc
	Fn     string
	Args   []Expr
	Rets   []string
	Cases  []SelCase
	Alts   []Alt
	Checks []Guard
	Desc   string // how a trace describes the step
	reads  bool   // an expression reads shared memory
	RW     bool   // the lock is a sync.RWMutex
	// Atomic marks an instruction inside a function that runs as one step,
	// such as an operation of sync/atomic. AtomicCall marks a call of such a
	// function; Loc is then the memory it works on.
	Atomic     bool
	AtomicCall bool
}

// Visible reports whether other goroutines can observe or affect the step.
// Steps that are not visible never branch and are always enabled, so the
// search runs them eagerly.
func (in *Instr) Visible() bool {
	if in.Atomic {
		return false
	}
	switch in.Op {
	case OpCall:
		return in.AtomicCall
	case OpAssign, OpIf:
		return in.reads
	case OpJump, OpRet, OpGo, OpDefer, OpNew, OpMakeChan, OpPanic, OpResults, OpRecover, OpExit:
		return false
	case OpLoad, OpStore, OpDelete:
		return in.Loc.shared()
	}
	return true
}

// access reports the shared memory an instruction reads or writes, if any.
// By construction an instruction touches at most one shared location.
func (in *Instr) access() (loc *Loc, write, ok bool) {
	if in.Atomic {
		return nil, false, false
	}
	switch in.Op {
	case OpCall:
		return in.Loc, true, in.AtomicCall && in.Loc != nil
	case OpLoad:
		return in.Loc, false, in.Loc.shared()
	case OpStore, OpDelete:
		return in.Loc, true, in.Loc.shared()
	case OpAssign, OpIf:
		walkExpr(in.X, func(x Expr) {
			if r, isRead := x.(Read); isRead && r.Loc.shared() && loc == nil {
				loc = r.Loc
			}
		})
		return loc, false, loc != nil
	}
	return nil, false, false
}

type LocalVar struct {
	Name string
	Zero Value
}

type Func struct {
	Name    string
	Params  []string
	Locals  []LocalVar // including params and temporaries
	Instrs  []*Instr
	Results int
	// Exit is where a function with named results goes once its deferred
	// calls have run, to read the results they may have changed; -1 if none.
	Exit     int
	ZeroRets []Value // what the function returns if a panic in it is recovered
	Recovers bool    // its body calls recover
}

type Global struct {
	Name string
	Init Value
	Pos  token.Position
	Type string
}

type Invariant struct {
	Name string
	Cond Expr
	Pos  token.Position
}

// Program is a translated package.
type Program struct {
	Name       string // module name
	File       string
	API        bool // exported functions are actions; otherwise main runs once
	Race       bool // report data races
	Callers    int  // API mode: how many goroutines call the actions
	Globals    []*Global
	Funcs      map[string]*Func
	Order      []string
	Invariants []*Invariant
	Heap       map[string]Value  // objects that exist at start
	HeapNames  map[string]string // heap objects that are package-level variables
	Chans      map[string]chanState
	MainN      int // objects main's goroutine created during initialisation
	Labels     map[string]*Instr
	Notes      []string // things the user should know about the translation
}

func (p *Program) global(name string) *Global {
	for _, g := range p.Globals {
		if g.Name == name {
			return g
		}
	}
	return nil
}

type runtimeError string

func (e runtimeError) Error() string { return string(e) }

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// idLess orders goroutine and object IDs ("0.1.2") as integer sequences.
func idLess(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, _ := strconv.Atoi(as[i])
		y, _ := strconv.Atoi(bs[i])
		if x != y {
			return x < y
		}
	}
	return len(as) < len(bs)
}

// walkExpr calls fn for x and every expression inside it.
func walkExpr(x Expr, fn func(Expr)) {
	if x == nil {
		return
	}
	fn(x)
	path := func(p []PathElem) {
		for _, el := range p {
			walkExpr(el.Index, fn)
			walkExpr(el.Key, fn)
		}
	}
	switch x := x.(type) {
	case Bin:
		walkExpr(x.X, fn)
		walkExpr(x.Y, fn)
	case Un:
		walkExpr(x.X, fn)
	case Field:
		walkExpr(x.X, fn)
	case Index:
		walkExpr(x.X, fn)
		walkExpr(x.I, fn)
	case Len:
		walkExpr(x.X, fn)
	case Append:
		walkExpr(x.X, fn)
		for _, e := range x.Elems {
			walkExpr(e, fn)
		}
	case Concat:
		walkExpr(x.X, fn)
		walkExpr(x.Y, fn)
	case Slice:
		walkExpr(x.X, fn)
		walkExpr(x.Lo, fn)
		walkExpr(x.Hi, fn)
	case MkRec:
		for _, e := range x.Vals {
			walkExpr(e, fn)
		}
	case MkSeq:
		for _, e := range x.Elems {
			walkExpr(e, fn)
		}
	case Repeat:
		walkExpr(x.N, fn)
		walkExpr(x.V, fn)
	case With:
		walkExpr(x.X, fn)
		path(x.Path)
		walkExpr(x.V, fn)
	case PtrAdd:
		walkExpr(x.X, fn)
		path(x.Path)
	case Sprintf:
		for _, e := range x.Args {
			walkExpr(e, fn)
		}
	case Cond:
		walkExpr(x.C, fn)
		walkExpr(x.A, fn)
		walkExpr(x.B, fn)
	case Read:
		walkExpr(x.Loc.Ptr, fn)
		path(x.Loc.Path)
	case MkMap:
		for i := range x.Keys {
			walkExpr(x.Keys[i], fn)
			walkExpr(x.Vals[i], fn)
		}
	case SetEmpty:
		walkExpr(x.X, fn)
	case SetWithout:
		walkExpr(x.X, fn)
		walkExpr(x.E, fn)
	}
}

// exprs calls fn for every expression an instruction evaluates.
func (in *Instr) exprs(fn func(Expr)) {
	walkExpr(in.X, fn)
	walkExpr(in.Y, fn)
	for _, a := range in.Args {
		walkExpr(a, fn)
	}
	if in.Loc != nil {
		walkExpr(in.Loc.Ptr, fn)
		for _, el := range in.Loc.Path {
			walkExpr(el.Index, fn)
			walkExpr(el.Key, fn)
		}
	}
	for _, c := range in.Cases {
		walkExpr(c.Ch, fn)
		walkExpr(c.Val, fn)
	}
	for _, c := range in.Checks {
		walkExpr(c.Cond, fn)
	}
}

// substLocal replaces the local name in x by with.
func substLocal(x Expr, name string, with Expr) Expr {
	sub := func(e Expr) Expr { return substLocal(e, name, with) }
	path := func(p []PathElem) []PathElem {
		out := make([]PathElem, len(p))
		for i, el := range p {
			out[i] = el
			if el.Index != nil {
				out[i].Index = sub(el.Index)
			}
			if el.Key != nil {
				out[i].Key = sub(el.Key)
			}
		}
		return out
	}
	list := func(xs []Expr) []Expr {
		out := make([]Expr, len(xs))
		for i, e := range xs {
			out[i] = sub(e)
		}
		return out
	}
	switch x := x.(type) {
	case nil:
		return nil
	case Local:
		if x.Name == name {
			return with
		}
		return x
	case Bin:
		return Bin{x.Op, sub(x.X), sub(x.Y)}
	case Un:
		return Un{x.Op, sub(x.X)}
	case Field:
		return Field{sub(x.X), x.Name}
	case Index:
		return Index{sub(x.X), sub(x.I)}
	case Len:
		return Len{sub(x.X)}
	case Append:
		return Append{sub(x.X), list(x.Elems)}
	case Concat:
		return Concat{sub(x.X), sub(x.Y)}
	case Slice:
		return Slice{sub(x.X), sub(x.Lo), sub(x.Hi)}
	case MkRec:
		return MkRec{x.Keys, list(x.Vals)}
	case MkSeq:
		return MkSeq{list(x.Elems)}
	case Repeat:
		return Repeat{sub(x.N), sub(x.V)}
	case With:
		return With{sub(x.X), path(x.Path), sub(x.V)}
	case PtrAdd:
		return PtrAdd{sub(x.X), path(x.Path)}
	case Sprintf:
		return Sprintf{x.Format, list(x.Args), x.Kinds}
	case Cond:
		return Cond{sub(x.C), sub(x.A), sub(x.B)}
	case Read:
		return Read{&Loc{Kind: x.Loc.Kind, Name: x.Loc.Name, Ptr: sub(x.Loc.Ptr), Path: path(x.Loc.Path), Header: x.Loc.Header, Map: x.Loc.Map}}
	case MkMap:
		return MkMap{list(x.Keys), list(x.Vals)}
	case SetEmpty:
		return SetEmpty{sub(x.X)}
	case SetWithout:
		return SetWithout{sub(x.X), sub(x.E)}
	}
	return x
}

// A float is modelled as an exact fraction n/d in lowest terms with d > 0.
var ratKeys = []string{"n", "d"}

func gcd(a, b int) int {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func ratValue(n, d int) Rec {
	if d < 0 {
		n, d = -n, -d
	}
	if k := gcd(n, d); k > 1 {
		n, d = n/k, d/k
	}
	if n > 1<<31-1 || n < -(1<<31) || d > 1<<31-1 {
		panic(runtimeError("a floating-point value outgrew the exact fractions gotlaplus uses"))
	}
	return Rec{Keys: ratKeys, Vals: []Value{n, d}}
}

// strSeq is a Go string as the model holds it: a sequence of bytes.
func strSeq(s string) Seq {
	out := make(Seq, len(s))
	for i := 0; i < len(s); i++ {
		out[i] = int(s[i])
	}
	return out
}

// seqStr turns a sequence of bytes back into a Go string, for display.
func seqStr(v Value) (string, bool) {
	s, ok := v.(Seq)
	if !ok {
		return "", false
	}
	out := make([]byte, len(s))
	for i, e := range s {
		n, isInt := e.(int)
		if !isInt || n < 0 || n > 255 {
			return "", false
		}
		out[i] = byte(n)
	}
	return string(out), true
}

// digits is the decimal form of n as a string value.
func digits(n int) Seq { return strSeq(strconv.Itoa(n)) }

// seqLess orders two sequences of integers, as Go orders strings.
func seqLess(a, b Seq) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if x, y := a[i].(int), b[i].(int); x != y {
			return x < y
		}
	}
	return len(a) < len(b)
}
