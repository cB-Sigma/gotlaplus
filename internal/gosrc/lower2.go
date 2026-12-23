package gosrc

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// An interface value is a record of its dynamic type's name and the value.
// A function value is a record of the function's name and the pointers to
// the variables it captured.
var (
	ifaceKeys = []string{"type", "val"}
	funcKeys  = []string{"fn", "env"}
)

func nilIface() Rec { return Rec{Keys: ifaceKeys, Vals: []Value{"", Rec{}}} }
func nilFunc() Rec  { return Rec{Keys: funcKeys, Vals: []Value{"", Seq{}}} }

// tag names a dynamic type.
func (l *lowerer) tag(t types.Type) string {
	return types.TypeString(types.Default(t), func(p *types.Package) string {
		if p == l.pkg {
			return ""
		}
		return p.Name()
	})
}

// typeOf is the type of an expression, with the type parameters of the
// generic function being translated replaced by its type arguments.
func (b *fb) typeOf(e ast.Expr) types.Type { return substType(b.l.info.Types[e].Type, b.env) }

func (b *fb) zero(at ast.Node, t types.Type) Value { return b.l.zero(at, substType(t, b.env)) }

// instance is one use of a generic function or method: its declaration and
// what its type parameters stand for.
type instance struct {
	decl string
	env  map[*types.TypeParam]types.Type
}

// substType replaces type parameters in t by what env says they are.
func substType(t types.Type, env map[*types.TypeParam]types.Type) types.Type {
	if len(env) == 0 || t == nil {
		return t
	}
	sub := func(t types.Type) types.Type { return substType(t, env) }
	tuple := func(tu *types.Tuple) *types.Tuple {
		vars := make([]*types.Var, tu.Len())
		for i := range vars {
			v := tu.At(i)
			vars[i] = types.NewVar(v.Pos(), v.Pkg(), v.Name(), sub(v.Type()))
		}
		return types.NewTuple(vars...)
	}
	switch t := t.(type) {
	case *types.TypeParam:
		if r, ok := env[t]; ok {
			return r
		}
	case *types.Pointer:
		return types.NewPointer(sub(t.Elem()))
	case *types.Slice:
		return types.NewSlice(sub(t.Elem()))
	case *types.Array:
		return types.NewArray(sub(t.Elem()), t.Len())
	case *types.Map:
		return types.NewMap(sub(t.Key()), sub(t.Elem()))
	case *types.Chan:
		return types.NewChan(t.Dir(), sub(t.Elem()))
	case *types.Tuple:
		return tuple(t)
	case *types.Signature:
		return types.NewSignatureType(nil, nil, nil, tuple(t.Params()), tuple(t.Results()), t.Variadic())
	case *types.Struct:
		fields := make([]*types.Var, t.NumFields())
		tags := make([]string, t.NumFields())
		for i := range fields {
			f := t.Field(i)
			fields[i] = types.NewField(f.Pos(), f.Pkg(), f.Name(), sub(f.Type()), f.Embedded())
			tags[i] = t.Tag(i)
		}
		return types.NewStruct(fields, tags)
	case *types.Named:
		if t.TypeArgs().Len() == 0 {
			return t
		}
		args := make([]types.Type, t.TypeArgs().Len())
		for i := range args {
			args[i] = sub(t.TypeArgs().At(i))
		}
		if inst, err := types.Instantiate(nil, t.Origin(), args, false); err == nil {
			return inst
		}
	}
	return t
}

// instantiate names the copy of a generic function or method that a call
// needs, and records what its type parameters stand for. It returns the
// plain name for a function that is not generic.
func (b *fb) instantiate(fn *types.Func, call *ast.CallExpr) string {
	orig := fn.Origin()
	name := b.l.funcName(orig)
	sig := orig.Type().(*types.Signature)
	var params *types.TypeParamList
	var args []types.Type
	switch {
	case sig.TypeParams().Len() > 0:
		params = sig.TypeParams()
		var id *ast.Ident
		fun := ast.Unparen(call.Fun)
		if ix, ok := fun.(*ast.IndexExpr); ok {
			fun = ix.X
		}
		if ix, ok := fun.(*ast.IndexListExpr); ok {
			fun = ix.X
		}
		switch f := fun.(type) {
		case *ast.Ident:
			id = f
		case *ast.SelectorExpr:
			id = f.Sel
		}
		inst, ok := b.l.info.Instances[id]
		if id == nil || !ok {
			b.l.fail(call, "this use of the generic function %s", name)
		}
		for i := 0; i < inst.TypeArgs.Len(); i++ {
			args = append(args, substType(inst.TypeArgs.At(i), b.env))
		}
	case sig.RecvTypeParams().Len() > 0:
		params = sig.RecvTypeParams()
		recv := substType(fn.Type().(*types.Signature).Recv().Type(), b.env)
		if p, ok := recv.(*types.Pointer); ok {
			recv = p.Elem()
		}
		named, ok := recv.(*types.Named)
		if !ok || named.TypeArgs().Len() != params.Len() {
			panic(&Unsupported{Pos: b.cur, What: "this call of the generic method " + name})
		}
		for i := 0; i < named.TypeArgs().Len(); i++ {
			args = append(args, named.TypeArgs().At(i))
		}
	default:
		return name
	}
	env := map[*types.TypeParam]types.Type{}
	tags := make([]string, len(args))
	for i, a := range args {
		if _, open := a.(*types.TypeParam); open {
			panic(&Unsupported{Pos: b.cur, What: "this use of the generic function " + name})
		}
		env[params.At(i)] = a
		tags[i] = b.l.tag(a)
	}
	full := name + "[" + strings.Join(tags, ",") + "]"
	b.l.instances[full] = &instance{decl: name, env: env}
	return full
}

func (b *fb) isNil(e ast.Expr) bool {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = p.X
	}
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil" && b.l.info.Types[e].IsNil()
}

// exprTo evaluates e for use where a value of type to is expected, boxing
// it when to is an interface and e is not.
func (b *fb) exprTo(e ast.Expr, to types.Type) Expr {
	if b.isNil(e) {
		if to == nil {
			b.l.fail(e, "nil here")
		}
		return Const{b.zero(e, to)}
	}
	return b.conv(b.expr(e), b.typeOf(e), to)
}

func (b *fb) conv(x Expr, from, to types.Type) Expr {
	from, to = substType(from, b.env), substType(to, b.env)
	if to == nil || from == nil || !types.IsInterface(to) || types.IsInterface(from) {
		return x
	}
	named := from
	if p, ok := named.(*types.Pointer); ok {
		named = p.Elem()
	}
	if n, ok := named.(*types.Named); ok && n.TypeArgs().Len() > 0 {
		// Remember the type, so that method calls through the interface
		// know it can be there.
		seen := false
		for _, t := range b.l.boxed {
			if types.Identical(t, n) {
				seen = true
			}
		}
		if !seen {
			b.l.boxed = append(b.l.boxed, n)
		}
	}
	return MkRec{Keys: ifaceKeys, Vals: []Expr{Const{b.l.tag(from)}, x}}
}

// funcValue is a declared function used as a value.
func (b *fb) funcValue(fn *types.Func, at ast.Node) Expr {
	name := b.l.funcName(fn)
	if _, ok := b.l.decls[name]; !ok {
		b.l.fail(at, "%s as a value: that package is not one gotlaplus translates", name)
	}
	b.l.need(name)
	return MkRec{Keys: funcKeys, Vals: []Expr{Const{name}, MkSeq{}}}
}

// methodValue is x.Method used as a value: the method bound to x.
func (b *fb) methodValue(sel *ast.SelectorExpr) Expr {
	s := b.l.info.Selections[sel]
	if isSyncType(methodOwner(s)) {
		return b.syncFuncValue(sel)
	}
	if types.IsInterface(s.Recv()) {
		b.l.fail(sel, "the method value %s on an interface", sel.Sel.Name)
	}
	fn := s.Obj().(*types.Func)
	name := b.l.funcName(fn)
	if _, ok := b.l.decls[name]; !ok {
		b.l.fail(sel, "%s as a value", name)
	}
	b.l.need(name)
	return MkRec{Keys: funcKeys, Vals: []Expr{Const{name}, MkSeq{[]Expr{b.receiver(sel, fn)}}}}
}

// namedTypes lists the named, non-generic types of the translated packages.
func (l *lowerer) namedTypes() []*types.Named {
	if l.named != nil {
		return l.named
	}
	for _, u := range l.units {
		scope := u.pkg.Scope()
		for _, name := range scope.Names() {
			tn, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || tn.IsAlias() {
				continue
			}
			if n, ok := tn.Type().(*types.Named); ok && n.TypeParams().Len() == 0 {
				l.named = append(l.named, n)
			}
		}
	}
	return l.named
}

// implementers lists the dynamic types an interface value can hold, as far
// as its methods are concerned: each named type T, and *T, that has them.
func (l *lowerer) implementers(iface types.Type) []types.Type {
	it, ok := iface.Underlying().(*types.Interface)
	if !ok {
		return nil
	}
	var out []types.Type
	candidates := append([]*types.Named(nil), l.namedTypes()...)
	for _, t := range l.boxed {
		candidates = append(candidates, t.(*types.Named))
	}
	for _, n := range candidates {
		if _, isIface := n.Underlying().(*types.Interface); isIface {
			continue
		}
		if types.Implements(n, it) {
			out = append(out, n)
		}
		if p := types.NewPointer(n); types.Implements(p, it) {
			out = append(out, p)
		}
	}
	return out
}

// typeTest is the condition "the interface value x holds a t".
func (b *fb) typeTest(x Expr, t types.Type) Expr {
	tagOf := Field{x, "type"}
	it, isIface := t.Underlying().(*types.Interface)
	if !isIface {
		return Bin{"==", tagOf, Const{b.l.tag(t)}}
	}
	if it.NumMethods() == 0 {
		return Bin{"!=", tagOf, Const{""}}
	}
	var cond Expr = Const{false}
	for i, dyn := range b.l.implementers(t) {
		one := Bin{"==", tagOf, Const{b.l.tag(dyn)}}
		if i == 0 {
			cond = one
		} else {
			cond = Bin{"||", cond, one}
		}
	}
	return cond
}

// asserted is x seen as a t, once typeTest holds.
func (b *fb) asserted(x Expr, t types.Type) Expr {
	if types.IsInterface(t) {
		return x
	}
	return Field{x, "val"}
}

// ifaceCall lowers x.M(args) where x is an interface: a branch per dynamic
// type that x can hold.
func (b *fb) ifaceCall(sel *ast.SelectorExpr, e *ast.CallExpr, want int) []Expr {
	s := b.l.info.Selections[sel]
	x := b.temp(nilIface())
	b.emit(&Instr{Op: OpAssign, Dst: x, X: b.expr(sel.X)})
	args := b.callArgs(e, s.Obj().Type().(*types.Signature))
	rets, out := b.resultTemps(e)
	b.invoke(Local{x}, substType(s.Recv(), b.env), sel.Sel.Name, args, rets, e)
	for len(out) < want {
		out = append(out, nil)
	}
	return out
}

// invoke calls method name on the interface value x, whose static type is
// iface. The choice of implementation is made by a dispatch function, one
// per interface method, with a branch per dynamic type.
func (b *fb) invoke(x Expr, iface types.Type, method string, args []Expr, rets []string, at ast.Node) {
	name := b.l.dispatcher(iface, method, at)
	b.checks = append(b.checks, Guard{Cond: Bin{"!=", Field{x, "type"}, Const{""}}, Msg: "invalid memory address or nil pointer dereference"})
	b.emit(&Instr{Op: OpCall, Fn: name, Args: append([]Expr{x}, args...)})
	if len(rets) > 0 {
		b.emit(&Instr{Op: OpResults, Rets: rets})
	}
}

// dispatcher returns the name of the function that calls method on
// whatever an iface value holds. The function is built at the end, when
// every type that can be in an interface is known.
func (l *lowerer) dispatcher(iface types.Type, method string, at ast.Node) string {
	name := "iface$" + l.tag(iface) + "$" + method
	for _, d := range l.dispatchers {
		if d.name == name {
			return name
		}
	}
	l.dispatchers = append(l.dispatchers, &dispatch{name: name, iface: iface, method: method, at: at})
	if _, known := l.prog.Funcs[name]; !known {
		l.prog.Funcs[name] = nil
	}
	return name
}

func (l *lowerer) buildDispatcher(spec *dispatch) {
	name, iface, method, at := spec.name, spec.iface, spec.method, spec.at
	it := iface.Underlying().(*types.Interface)
	var sig *types.Signature
	for i := 0; i < it.NumMethods(); i++ {
		if m := it.Method(i); m.Name() == method {
			sig = m.Type().(*types.Signature)
		}
	}
	if sig == nil {
		l.fail(at, "the method %s", method)
	}
	d := l.newFunc(name, nil)
	d.pos(at)
	x := d.declare("x", nilIface())
	d.fn.Params = []string{x}
	var args []Expr
	for i := 0; i < sig.Params().Len(); i++ {
		p := d.declare("a", l.zero(at, sig.Params().At(i).Type()))
		d.fn.Params = append(d.fn.Params, p)
		args = append(args, Local{p})
	}
	var rets []string
	var results []Expr
	for i := 0; i < sig.Results().Len(); i++ {
		r := d.temp(l.zero(at, sig.Results().At(i).Type()))
		rets, results = append(rets, r), append(results, Local{r})
	}
	d.fn.Results = len(rets)
	for i := 0; i < sig.Results().Len(); i++ {
		d.fn.ZeroRets = append(d.fn.ZeroRets, l.zero(at, sig.Results().At(i).Type()))
	}
	for _, dyn := range l.implementers(iface) {
		br := d.emit(&Instr{Op: OpIf, X: Bin{"==", Field{Local{x}, "type"}, Const{l.tag(dyn)}}})
		named := dyn
		if p, ok := dyn.(*types.Pointer); ok {
			named = p.Elem()
		}
		obj, index, _ := types.LookupFieldOrMethod(dyn, false, named.(*types.Named).Obj().Pkg(), method)
		fn, ok := obj.(*types.Func)
		if !ok {
			l.fail(at, "the method %s on %s", method, dyn)
		}
		recv := d.dynRecv(Field{Local{x}, "val"}, dyn, index, fn, at)
		if owner := fn.Type().(*types.Signature).Recv().Type(); isSyncType(owner) && !types.IsInterface(owner) {
			// The method is promoted from an embedded sync object, as when
			// a struct that embeds sync.Mutex is used as a sync.Locker.
			if len(args) > 0 || len(rets) > 0 {
				l.fail(at, "the method %s of an embedded sync.%s through an interface", method, syncName(owner))
			}
			d.syncCall(&Loc{Kind: LPtr, Ptr: recv}, syncName(owner), method, nil)
			d.emit(&Instr{Op: OpRet})
			d.fn.Instrs[br].Else = d.here()
			continue
		}
		callee := l.funcName(fn)
		if owner := fn.Type().(*types.Signature).Recv().Type(); types.IsInterface(owner) {
			// The method comes from an interface embedded in the struct:
			// dispatch again on that field's value.
			inner := d.temp(nilIface())
			d.emit(&Instr{Op: OpAssign, Dst: inner, X: recv})
			recv = Local{inner}
			d.checks = append(d.checks, Guard{Cond: Bin{"!=", Field{recv, "type"}, Const{""}}, Msg: "invalid memory address or nil pointer dereference"})
			callee = l.dispatcher(owner, method, at)
		} else {
			if _, have := l.decls[callee]; !have {
				l.fail(at, "the call to %s", callee)
			}
			callee = d.instantiate(fn, nil)
			l.need(callee)
		}
		d.emit(&Instr{Op: OpCall, Fn: callee, Args: append([]Expr{recv}, args...)})
		if len(rets) > 0 {
			d.emit(&Instr{Op: OpResults, Rets: rets})
		}
		d.emit(&Instr{Op: OpRet, Args: results})
		d.fn.Instrs[br].Else = d.here()
	}
	d.emit(&Instr{Op: OpPanic, X: Const{Rec{Keys: ifaceKeys, Vals: []Value{"string", strSeq("method call on an interface holding a type gotlaplus did not expect")}}}})
	d.finish(nil)
}

// errorText is err.Error() as a string, or "<nil>".
func (b *fb) errorText(err Expr, t types.Type, at ast.Node) Expr {
	return b.textOf(err, t, "Error", at)
}

// textOf is what the interface value's method returns, or "<nil>".
func (b *fb) textOf(v Expr, t types.Type, method string, at ast.Node) Expr {
	x := b.temp(nilIface())
	b.emit(&Instr{Op: OpAssign, Dst: x, X: v})
	text := b.temp(Seq{})
	b.emit(&Instr{Op: OpAssign, Dst: text, X: StrLit{"<nil>"}})
	br := b.emit(&Instr{Op: OpIf, X: Bin{"!=", Field{Local{x}, "type"}, Const{""}}})
	b.invoke(Local{x}, t, method, nil, []string{text}, at)
	b.fn.Instrs[br].Else = b.here()
	return Local{text}
}

// stringerType is interface{ String() string }, as in fmt.Stringer.
var stringerType = func() *types.Interface {
	str := types.Typ[types.String]
	sig := types.NewSignatureType(nil, nil, nil, nil, types.NewTuple(types.NewVar(token.NoPos, nil, "", str)), false)
	return types.NewInterfaceType([]*types.Func{types.NewFunc(token.NoPos, nil, "String", sig)}, nil).Complete()
}()

// errorf lowers fmt.Errorf: an errors.Wrapped holding the message and the
// %w operand.
func (b *fb) errorf(e *ast.CallExpr) Expr {
	f, ok := b.constValue(e.Args[0])
	if !ok {
		b.l.fail(e, "a format string that is not a constant")
	}
	format := f.(string)
	var wrapped Expr = Const{nilIface()}
	// %w formats like %v; remember which argument it was.
	if i := strings.Index(format, "%w"); i >= 0 {
		n := strings.Count(format[:i], "%") - 2*strings.Count(format[:i], "%%")
		if n+1 >= len(e.Args) {
			b.l.fail(e, "a %%w without an argument")
		}
		w := b.temp(nilIface())
		b.emit(&Instr{Op: OpAssign, Dst: w, X: b.exprTo(e.Args[n+1], errorType)})
		wrapped = Local{w}
		format = strings.Replace(format, "%w", "%v", 1)
		b.wrapArg = e.Args[n+1]
	}
	msg := b.sprintfText(format, e.Args[0], e.Args[1:], wrapped)
	b.wrapArg = nil
	if _, have := b.l.decls["errors.Wrapped.Error"]; !have {
		b.l.fail(e, "fmt.Errorf (import errors as well so that gotlaplus can build the error)")
	}
	dst := b.temp(Ptr{})
	b.emit(&Instr{Op: OpNew, Dst: dst, X: MkRec{Keys: []string{"Msg", "Err"}, Vals: []Expr{msg, wrapped}}})
	return MkRec{Keys: ifaceKeys, Vals: []Expr{Const{"*errors.Wrapped"}, Local{dst}}}
}

var errorType = types.Universe.Lookup("error").Type()

// dynRecv turns an interface's value into the receiver a method wants.
func (b *fb) dynRecv(val Expr, dyn types.Type, index []int, fn *types.Func, at ast.Node) Expr {
	_, dynPtr := dyn.(*types.Pointer)
	cur := dyn
	// Walk through embedded fields to the one that declares the method.
	for _, i := range index[:len(index)-1] {
		st := cur
		if p, ok := st.Underlying().(*types.Pointer); ok {
			st = p.Elem()
		}
		field := st.Underlying().(*types.Struct).Field(i)
		if _, isPtr := cur.Underlying().(*types.Pointer); isPtr {
			val = PtrAdd{X: val, Path: []PathElem{{Field: field.Name()}}}
			if _, fieldPtr := field.Type().Underlying().(*types.Pointer); fieldPtr {
				val = b.load(b.deref(val), Ptr{})
				cur = field.Type()
			} else {
				cur = types.NewPointer(field.Type())
			}
		} else {
			val = Field{val, field.Name()}
			cur = field.Type()
		}
		dynPtr = false
		if _, isPtr := cur.Underlying().(*types.Pointer); isPtr {
			dynPtr = true
		}
	}
	_, wantPtr := fn.Type().(*types.Signature).Recv().Type().(*types.Pointer)
	switch {
	case dynPtr == wantPtr:
		return val
	case dynPtr:
		elem := cur.Underlying().(*types.Pointer).Elem()
		return b.load(b.deref(val), b.zero(at, elem))
	}
	b.l.fail(at, "calling the pointer method %s on a value held in an interface", fn.Name())
	return nil
}

// callArgs evaluates a call's arguments for a function of type sig, boxing
// where a parameter is an interface and gathering variadic ones in a slice.
func (b *fb) callArgs(e *ast.CallExpr, sig *types.Signature) []Expr {
	n := sig.Params().Len()
	var args, extra []Expr
	for i, a := range e.Args {
		if sig.Variadic() && i >= n-1 && !e.Ellipsis.IsValid() {
			elem := sig.Params().At(n - 1).Type().(*types.Slice).Elem()
			extra = append(extra, b.exprTo(a, elem))
			continue
		}
		if i >= n {
			b.l.fail(e, "this call (a function's results used directly as several arguments)")
		}
		args = append(args, b.exprTo(a, sig.Params().At(i).Type()))
	}
	if sig.Variadic() && !e.Ellipsis.IsValid() {
		n := Const{len(extra)}
		args = append(args, b.newSlice(MkSeq{extra}, n, n))
	}
	if len(args) != n {
		b.l.fail(e, "this call (a function's results used directly as several arguments)")
	}
	return args
}

// resultTemps declares temporaries for a call's results.
func (b *fb) resultTemps(at ast.Expr) (rets []string, out []Expr) {
	if sig, ok := b.typeOf(at).(*types.Tuple); ok {
		for i := 0; i < sig.Len(); i++ {
			t := b.temp(b.zero(at, sig.At(i).Type()))
			rets, out = append(rets, t), append(out, Local{t})
		}
	} else if tv := b.l.info.Types[at]; tv.Type != nil && !tv.IsVoid() {
		t := b.temp(b.zero(at, tv.Type))
		rets, out = append(rets, t), append(out, Local{t})
	}
	return rets, out
}

// dynCall calls a function value.
func (b *fb) dynCall(e *ast.CallExpr, want int) []Expr {
	sig, ok := b.typeOf(e.Fun).Underlying().(*types.Signature)
	if !ok {
		b.l.fail(e, "this call")
	}
	fv := b.temp(nilFunc())
	b.emit(&Instr{Op: OpAssign, Dst: fv, X: b.expr(e.Fun)})
	args := b.callArgs(e, sig)
	rets, out := b.resultTemps(e)
	b.checks = append(b.checks, Guard{Cond: Bin{"!=", Field{Local{fv}, "fn"}, Const{""}}, Msg: "invalid memory address or nil pointer dereference"})
	b.emit(&Instr{Op: OpCall, X: Local{fv}, Args: args})
	if len(rets) > 0 {
		b.emit(&Instr{Op: OpResults, Rets: rets})
	}
	for len(out) < want {
		out = append(out, nil)
	}
	return out
}

// assertExpr lowers x.(T) used for its value alone: it panics when x does
// not hold a T.
func (b *fb) assertExpr(e *ast.TypeAssertExpr) Expr {
	t := b.typeOf(e.Type)
	if b.inv {
		// A rule is one expression; it takes the assertion on trust.
		return b.asserted(b.expr(e.X), t)
	}
	x := b.temp(nilIface())
	b.emit(&Instr{Op: OpAssign, Dst: x, X: b.expr(e.X)})
	out := b.temp(b.zero(e, t))
	b.checks = append(b.checks, Guard{Cond: b.typeTest(Local{x}, t), Msg: "interface conversion: the value is not a " + b.l.tag(t)})
	b.emit(&Instr{Op: OpAssign, Dst: out, X: b.asserted(Local{x}, t)})
	return Local{out}
}

// assertOk lowers v, ok := x.(T).
func (b *fb) assertOk(e *ast.TypeAssertExpr) (v, ok Expr) {
	t := b.typeOf(e.Type)
	x := b.temp(nilIface())
	b.emit(&Instr{Op: OpAssign, Dst: x, X: b.expr(e.X)})
	cond := b.typeTest(Local{x}, t)
	return Cond{cond, b.asserted(Local{x}, t), Const{b.zero(e, t)}}, cond
}

func (b *fb) typeSwitch(s *ast.TypeSwitchStmt) {
	if s.Init != nil {
		b.stmt(s.Init)
		b.pos(s)
	}
	var subject ast.Expr
	switch a := s.Assign.(type) {
	case *ast.ExprStmt:
		subject = a.X.(*ast.TypeAssertExpr).X
	case *ast.AssignStmt:
		subject = a.Rhs[0].(*ast.TypeAssertExpr).X
	}
	x := b.temp(nilIface())
	b.emit(&Instr{Op: OpAssign, Dst: x, X: b.expr(subject)})
	lp := &loop{isSwitch: true}
	b.loops = append(b.loops, lp)
	var ends []int
	var deflt *ast.CaseClause
	clause := func(cc *ast.CaseClause, single types.Type) {
		if obj, ok := b.l.info.Implicits[cc].(*types.Var); ok {
			var v Expr = Local{x}
			if single != nil {
				v = b.asserted(Local{x}, single)
			}
			b.defineObj(obj, cc, v)
		}
		for _, st := range cc.Body {
			b.stmt(st)
		}
		ends = append(ends, b.emit(&Instr{Op: OpJump}))
	}
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		if cc.List == nil {
			deflt = cc
			continue
		}
		b.pos(cc)
		var cond Expr
		var single types.Type
		for _, te := range cc.List {
			var one Expr
			if b.isNil(te) {
				one = Bin{"==", Field{Local{x}, "type"}, Const{""}}
			} else {
				one = b.typeTest(Local{x}, b.typeOf(te))
				if len(cc.List) == 1 {
					single = b.typeOf(te)
				}
			}
			if cond == nil {
				cond = one
			} else {
				cond = Bin{"||", cond, one}
			}
		}
		br := b.emit(&Instr{Op: OpIf, X: cond})
		clause(cc, single)
		b.fn.Instrs[br].Else = b.here()
	}
	if deflt != nil {
		b.pos(deflt)
		clause(deflt, nil)
	}
	b.patch(ends, b.here())
	b.patch(lp.brk, b.here())
	b.loops = b.loops[:len(b.loops)-1]
}

// defineObj declares the local for obj and gives it its first value.
func (b *fb) defineObj(obj *types.Var, at ast.Node, v Expr) {
	if obj.Name() == "_" {
		return
	}
	var zero Value = Ptr{}
	if !b.l.escaped[obj] {
		zero = b.zero(at, obj.Type())
	}
	name := b.declare(obj.Name(), zero)
	b.names[obj] = name
	if b.l.escaped[obj] {
		b.emit(&Instr{Op: OpNew, Dst: name, X: v})
		return
	}
	b.emit(&Instr{Op: OpAssign, Dst: name, X: v})
}

// sprintf lowers fmt.Sprintf(format, args...). Only %d, %s, %v, %t, %q and
// %% are understood, on integers, strings, booleans and errors. With
// lenient, a format outside that is kept as text (good enough for a panic
// message).
func (b *fb) sprintf(format ast.Expr, args []ast.Expr, lenient bool) Expr {
	f, ok := b.constValue(format)
	if !ok {
		b.l.fail(format, "a format string that is not a constant")
	}
	text := f.(string)
	if lenient {
		if _, problem := b.sprintfCheck(text, args); problem != "" {
			legacy := Sprintf{Format: text}
			for _, a := range args {
				legacy.Args = append(legacy.Args, b.expr(a))
			}
			return legacy
		}
	}
	return b.sprintfText(text, format, args, nil)
}

// sprintfCheck works out how each argument is formatted, or says why the
// format cannot be translated.
func (b *fb) sprintfCheck(text string, args []ast.Expr) (kinds []byte, problem string) {
	pieces, problem := formatPieces(text)
	if problem != "" {
		return nil, problem
	}
	n := 0
	for _, p := range pieces {
		if p.verb != 0 {
			n++
		}
	}
	if n != len(args) {
		return nil, "a format whose verbs do not match its arguments"
	}
	kinds = []byte{}
	var verbs []byte
	for _, p := range pieces {
		if p.verb != 0 {
			verbs = append(verbs, p.verb)
		}
	}
	for i, a := range args {
		t := b.typeOf(a)
		basic, isBasic := t.Underlying().(*types.Basic)
		switch {
		case verbs[i] != 'd' && types.Implements(t, errorType.Underlying().(*types.Interface)):
			kinds = append(kinds, 'e') // fmt calls its Error method
		case verbs[i] != 'd' && types.Implements(t, stringerType):
			kinds = append(kinds, 'S') // fmt calls its String method
		case isBasic && basic.Info()&types.IsInteger != 0:
			kinds = append(kinds, 'i')
		case isBasic && basic.Info()&types.IsString != 0:
			kinds = append(kinds, 's')
		case isBasic && basic.Info()&types.IsBoolean != 0:
			kinds = append(kinds, 'b')
		default:
			return nil, "formatting a value of type " + b.l.tag(t) + " (integers, strings, booleans, errors and types with a String method can be formatted)"
		}
	}
	return kinds, ""
}

// sprintfText builds the formatted string. An argument that is an error is
// replaced by its Error() text; first, when given, is the already evaluated
// first such argument.
func (b *fb) sprintfText(text string, at ast.Expr, args []ast.Expr, first Expr) Expr {
	kinds, problem := b.sprintfCheck(text, args)
	if problem != "" {
		b.l.fail(at, "%s", problem)
	}
	out := Sprintf{Format: text, Kinds: kinds}
	for i, a := range args {
		if kinds[i] == 'S' {
			val := b.conv(b.expr(a), b.typeOf(a), stringerType)
			out.Args = append(out.Args, b.textOf(val, stringerType, "String", a))
			out.Kinds[i] = 's'
			continue
		}
		if kinds[i] != 'e' {
			out.Args = append(out.Args, b.expr(a))
			continue
		}
		var err Expr
		if first != nil && b.sameAsFirstError(args, i) {
			err = first
		} else {
			err = b.conv(b.expr(a), b.typeOf(a), errorType)
		}
		out.Args = append(out.Args, b.errorText(err, errorType, a))
		out.Kinds[i] = 's'
	}
	return out
}

// sameAsFirstError reports whether argument i is the %w operand errorf has
// already evaluated. errorf turns the first %w into %v, and the operand is
// the error argument at that position; evaluating it twice would run its
// side effects twice.
func (b *fb) sameAsFirstError(args []ast.Expr, i int) bool { return b.wrapArg == args[i] }

type fmtPiece struct {
	text string
	verb byte // 0 for literal text
}

// formatPieces splits a format string into text and verbs.
func formatPieces(format string) (pieces []fmtPiece, problem string) {
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			pieces = append(pieces, fmtPiece{text: text.String()})
			text.Reset()
		}
	}
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			text.WriteByte(format[i])
			continue
		}
		i++
		if i == len(format) {
			return nil, "a format that ends in %"
		}
		switch format[i] {
		case '%':
			text.WriteByte('%')
		case 'd', 's', 'v', 't', 'q':
			flush()
			pieces = append(pieces, fmtPiece{verb: format[i]})
		default:
			return nil, "the format verb %" + string(format[i])
		}
	}
	flush()
	return pieces, ""
}

var _ = token.NoPos
