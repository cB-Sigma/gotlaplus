package gosrc

import (
	"go/ast"
	"go/types"
)

// A slice is a view onto an array on the heap: a pointer to the array, the
// offset of the slice's first element in it, a length and a capacity. Two
// slices of the same array see each other's writes, as in Go.
var sliceKeys = []string{"arr", "off", "len", "cap"}

func nilSlice() Rec { return Rec{Keys: sliceKeys, Vals: []Value{Ptr{}, 0, 0, 0}} }

func isSlice(t types.Type) bool {
	_, ok := t.Underlying().(*types.Slice)
	return ok
}

// held evaluates a slice once, into a temporary, so that its parts can be
// used several times.
func (b *fb) held(x Expr) Expr {
	if l, ok := x.(Local); ok {
		return l
	}
	t := b.temp(nilSlice())
	b.emit(&Instr{Op: OpAssign, Dst: t, X: x})
	return Local{t}
}

// newSlice allocates an array holding elems and returns a slice of its
// first n elements. The array has capacity c.
func (b *fb) newSlice(elems Expr, n, c Expr) Expr {
	arr := b.temp(Ptr{})
	b.emit(&Instr{Op: OpNew, Dst: arr, X: elems})
	return MkRec{Keys: sliceKeys, Vals: []Expr{Local{arr}, Const{0}, n, c}}
}

// elemLoc is the location of element i of slice sv, which must be a local.
func (b *fb) elemLoc(sv Expr, i Expr) *Loc {
	if !b.inv {
		b.checks = append(b.checks, Guard{
			Cond: Bin{"&&", Bin{">=", i, Const{0}}, Bin{"<", i, Field{sv, "len"}}},
			Msg:  "index out of range",
		})
	}
	return &Loc{Kind: LPtr, Ptr: Field{sv, "arr"}, Path: []PathElem{{Index: Bin{"+", Field{sv, "off"}, i}, Raw: true}}}
}

// contents reads all the elements of a slice as a sequence.
func (b *fb) contents(sv Expr) Expr {
	out := b.temp(Seq{})
	b.emit(&Instr{Op: OpSeg, Dst: out, X: sv})
	return Local{out}
}

// sliceExpr lowers x[lo:hi] and x[lo:hi:max].
func (b *fb) sliceExpr(e *ast.SliceExpr) Expr {
	part := func(x ast.Expr) Expr {
		if x == nil {
			return nil
		}
		return b.expr(x)
	}
	t := b.typeOf(e.X).Underlying()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem().Underlying()
	}
	switch u := t.(type) {
	case *types.Basic: // a string: a new string value
		x := b.expr(e.X)
		lo, hi := part(e.Low), part(e.High)
		var l, h Expr = Const{0}, Len{x}
		if lo != nil {
			l = lo
		}
		if hi != nil {
			h = hi
		}
		b.checks = append(b.checks, Guard{Cond: Bin{"&&", Bin{"&&", Bin{">=", l, Const{0}}, Bin{"<=", l, h}}, Bin{"<=", h, Len{x}}}, Msg: "slice bounds out of range"})
		return Slice{x, lo, hi}
	case *types.Array: // a slice of the array itself
		var arr Expr
		if _, isPtr := b.typeOf(e.X).Underlying().(*types.Pointer); isPtr {
			arr = b.expr(e.X)
			b.checks = append(b.checks, Guard{Cond: Bin{"!=", arr, Const{Ptr{}}}, Msg: "invalid memory address or nil pointer dereference"})
		} else {
			arr = b.addr(e.X)
		}
		n := Const{int(u.Len())}
		return b.reslice(MkRec{Keys: sliceKeys, Vals: []Expr{arr, Const{0}, n, n}}, part(e.Low), part(e.High), part(e.Max))
	case *types.Slice:
		return b.reslice(b.expr(e.X), part(e.Low), part(e.High), part(e.Max))
	}
	b.l.fail(e, "slicing a %s", b.typeOf(e.X))
	return nil
}

// reslice is s[lo:hi:max] for a slice value s.
func (b *fb) reslice(s Expr, lo, hi, max Expr) Expr {
	sv := b.held(s)
	var l, h, m Expr = Const{0}, Field{sv, "len"}, Field{sv, "cap"}
	if lo != nil {
		l = lo
	}
	if hi != nil {
		h = hi
	}
	if max != nil {
		m = max
	}
	b.checks = append(b.checks, Guard{
		Cond: Bin{"&&", Bin{"&&", Bin{">=", l, Const{0}}, Bin{"<=", l, h}}, Bin{"&&", Bin{"<=", h, m}, Bin{"<=", m, Field{sv, "cap"}}}},
		Msg:  "slice bounds out of range",
	})
	out := b.temp(nilSlice())
	b.emit(&Instr{Op: OpAssign, Dst: out, X: MkRec{Keys: sliceKeys, Vals: []Expr{
		Field{sv, "arr"}, Bin{"+", Field{sv, "off"}, l}, Bin{"-", h, l}, Bin{"-", m, l}}}})
	return Local{out}
}

// appendCall lowers append(s, ...).
func (b *fb) appendCall(e *ast.CallExpr) Expr {
	elem := b.typeOf(e).Underlying().(*types.Slice).Elem()
	in := &Instr{Op: OpAppend, Zero: b.zero(e, elem)}
	in.X = b.held(b.expr(e.Args[0]))
	if e.Ellipsis.IsValid() {
		in.Y = b.held(b.expr(e.Args[1]))
		in.Fn = "seq" // append(bytes, "text"...)
		if isSlice(b.typeOf(e.Args[1])) {
			in.Fn = "slice"
		}
	} else {
		for _, a := range e.Args[1:] {
			in.Args = append(in.Args, b.exprTo(a, elem))
		}
	}
	in.Dst = b.temp(nilSlice())
	b.emit(in)
	return Local{in.Dst}
}

// copyCall lowers copy(dst, src).
func (b *fb) copyCall(e *ast.CallExpr) Expr {
	in := &Instr{Op: OpCopy, Fn: "seq"}
	in.X = b.held(b.expr(e.Args[0]))
	in.Y = b.held(b.expr(e.Args[1]))
	if isSlice(b.typeOf(e.Args[1])) {
		in.Fn = "slice"
	}
	in.Dst = b.temp(0)
	b.emit(in)
	return Local{in.Dst}
}
