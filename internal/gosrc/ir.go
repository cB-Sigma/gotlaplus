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
	}
	// Read is a direct read of shared memory, allowed in invariants only.
	Read struct{ Loc *Loc }
)

// PathElem selects a field or an index.
type PathElem struct {
	Field string
	Index Expr // when Field is empty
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
}

func (l *Loc) shared() bool { return l.Kind != LLocal }

type Op int

const (
	OpAssign   Op = iota // Dst = X
	OpLoad               // Dst = *Loc
	OpStore              // *Loc = X
	OpJump               // goto Next
	OpIf                 // if X goto Next else goto Else
	OpCall               // Rets = Fn(Args)
	OpRet                // return Args
	OpGo                 // go Fn(Args)
	OpDefer              // defer Fn(Args)
	OpNew                // Dst = pointer to a new heap object holding X
	OpMakeChan           // Dst = make(chan, X)
	OpPanic              // panic(X)
	OpChoose             // Dst = any of 0..X-1
	OpPick               // call any of Alts (API mode)
	OpResults            // Rets = the results of the call that just returned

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
	X      Expr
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
}

// Visible reports whether other goroutines can observe or affect the step.
// Steps that are not visible never branch and are always enabled, so the
// search runs them eagerly.
func (in *Instr) Visible() bool {
	switch in.Op {
	case OpAssign, OpIf:
		return in.reads
	case OpJump, OpCall, OpRet, OpGo, OpDefer, OpNew, OpMakeChan, OpPanic, OpResults:
		return false
	case OpLoad, OpStore:
		return in.Loc.shared()
	}
	return true
}

// access reports the shared memory an instruction reads or writes, if any.
// By construction an instruction touches at most one shared location.
func (in *Instr) access() (loc *Loc, write, ok bool) {
	switch in.Op {
	case OpLoad:
		return in.Loc, false, in.Loc.shared()
	case OpStore:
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
	Heap       map[string]Value // objects that exist at start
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
	case Read:
		walkExpr(x.Loc.Ptr, fn)
		path(x.Loc.Path)
	}
}

// exprs calls fn for every expression an instruction evaluates.
func (in *Instr) exprs(fn func(Expr)) {
	walkExpr(in.X, fn)
	for _, a := range in.Args {
		walkExpr(a, fn)
	}
	if in.Loc != nil {
		walkExpr(in.Loc.Ptr, fn)
		for _, el := range in.Loc.Path {
			walkExpr(el.Index, fn)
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
			out[i] = PathElem{Field: el.Field}
			if el.Index != nil {
				out[i].Index = sub(el.Index)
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
		return Sprintf{x.Format, list(x.Args)}
	case Read:
		return Read{&Loc{Kind: x.Loc.Kind, Name: x.Loc.Name, Ptr: sub(x.Loc.Ptr), Path: path(x.Loc.Path)}}
	}
	return x
}
