package gosrc

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"strconv"
	"strings"
)

// Options control how a package is read.
type Options struct {
	Callers int      // API mode: goroutines calling the actions (default 1)
	Ints    []int    // values an int parameter of an action can take
	Strings []string // values a string parameter of an action can take
	Calls   int      // API mode: how many calls each caller makes; 0 for no limit
	NoRace  bool     // do not report data races
}

// Unsupported is the error for Go the translator does not handle.
type Unsupported struct {
	Pos  token.Position
	What string
}

func (e *Unsupported) Error() string {
	return fmt.Sprintf("%s:%d:%d: cannot translate %s", filepath.Base(e.Pos.Filename), e.Pos.Line, e.Pos.Column, e.What)
}

type lowerer struct {
	fset    *token.FileSet
	info    *types.Info
	pkg     *types.Package
	prog    *Program
	opts    Options
	lines   map[string][]string
	escaped map[types.Object]bool
	heapID  map[types.Object]string
	decls   map[string]*ast.FuncDecl
	pending []string
	lits    map[string]int
	units   []*unit
	named   []*types.Named
	// hasRecover says some function calls recover, so panics unwind.
	hasRecover bool
	instances  map[string]*instance
	// dispatchers are the interface-method dispatch functions to build, and
	// boxed the instantiated generic types that have been put in an
	// interface.
	dispatchers []*dispatch
	boxed       []types.Type
	// atomic lists the stand-in functions marked //gotlaplus:atomic: they
	// run as one step.
	// onestep lists those that stand for a locked section rather than for
	// a sync/atomic operation: what they touch is not a data race.
	atomic, onestep map[string]bool
}

type dispatch struct {
	name   string
	iface  types.Type
	method string
	at     ast.Node
	built  int // 1 + the number of boxed types it was built with; 0 if never
}

// Translate reads the Go files and lowers the package to a Program.
func Translate(files []string, opts Options) (prog *Program, err error) {
	if opts.Callers <= 0 {
		opts.Callers = 1
	}
	if opts.Ints == nil {
		opts.Ints = []int{0, 1, 2}
	}
	if opts.Strings == nil {
		opts.Strings = []string{"a", "b"}
	}
	ld := newLoader()
	main, err := ld.load(files)
	if err != nil {
		return nil, err
	}
	l := &lowerer{fset: ld.fset, info: ld.info, pkg: main.pkg, units: ld.units, opts: opts, lines: ld.lines, escaped: map[types.Object]bool{},
		heapID: map[types.Object]string{}, decls: map[string]*ast.FuncDecl{}, lits: map[string]int{}, instances: map[string]*instance{}, atomic: map[string]bool{}, onestep: map[string]bool{}}
	defer func() {
		if r := recover(); r != nil {
			if u, ok := r.(*Unsupported); ok {
				prog, err = nil, u
				return
			}
			panic(r)
		}
	}()
	base := strings.TrimSuffix(filepath.Base(files[0]), ".go")
	l.prog = &Program{Name: moduleName(base), File: files[0], Funcs: map[string]*Func{}, Heap: map[string]Value{}, HeapNames: map[string]string{},
		Labels: map[string]*Instr{}, Callers: opts.Callers, Race: !opts.NoRace}
	l.run()
	return l.prog, nil
}

func moduleName(s string) string {
	var b strings.Builder
	for i, r := range s {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (i > 0 && r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "Model"
	}
	return b.String()
}

func (l *lowerer) fail(n ast.Node, format string, args ...any) {
	panic(&Unsupported{Pos: l.fset.Position(n.Pos()), What: fmt.Sprintf(format, args...)})
}

// note records something the user should know about how the program was
// modelled.
func (l *lowerer) note(text string) {
	for _, n := range l.prog.Notes {
		if n == text {
			return
		}
	}
	l.prog.Notes = append(l.prog.Notes, text)
}

// isTimeAfter reports whether call is time.After(...), from outside or
// inside the time stand-in.
func (b *fb) isTimeAfter(call *ast.CallExpr) bool {
	if pkg, name := pkgFunc(b.l.info, call); pkg == "time" && name == "After" {
		return true
	}
	if id, ok := call.Fun.(*ast.Ident); ok {
		if fn, ok := b.l.info.Uses[id].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "time" && fn.Name() == "After" {
			return true
		}
	}
	return false
}

// isAtomic reports whether the function, or the generic function it is a
// copy of, is marked to run as one step.
func (l *lowerer) isAtomic(name string) bool {
	if inst := l.instances[name]; inst != nil {
		name = inst.decl
	}
	return l.atomic[name]
}

// qualified is a package-level name as the program knows it: bare in the
// package being checked, prefixed with the package name elsewhere.
func (l *lowerer) qualified(obj types.Object) string {
	if obj.Pkg() == nil || obj.Pkg() == l.pkg {
		return obj.Name()
	}
	return obj.Pkg().Name() + "." + obj.Name()
}

func isGlobal(v *types.Var) bool { return v.Pkg() != nil && v.Parent() == v.Pkg().Scope() }

func (l *lowerer) run() {
	var hasMain bool
	inits := map[*unit][]*ast.FuncDecl{}
	for _, u := range l.units {
		for _, f := range u.files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				name := l.funcName(l.info.Defs[fd.Name].(*types.Func))
				if fd.Recv == nil && fd.Name.Name == "init" {
					inits[u] = append(inits[u], fd)
					continue
				}
				l.decls[name] = fd
				if fd.Doc != nil {
					for _, c := range fd.Doc.List {
						switch c.Text {
						case "//gotlaplus:atomic":
							l.atomic[name] = true
						case "//gotlaplus:onestep":
							l.atomic[name] = true
							l.onestep[name] = true
						}
					}
				}
				if u.pkg == l.pkg && fd.Recv == nil && fd.Name.Name == "main" && l.pkg.Name() == "main" {
					hasMain = true
				}
			}
			l.findEscapes(f)
			ast.Inspect(f, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && id.Name == "recover" {
					if _, builtin := l.info.Uses[id].(*types.Builtin); builtin {
						l.hasRecover = true
					}
				}
				return true
			})
		}
	}
	// Globals, in declaration order.
	nextID := 0
	for _, u := range l.units {
		for _, f := range u.files {
			for _, d := range f.Decls {
				gd, ok := d.(*ast.GenDecl)
				if !ok || gd.Tok != token.VAR {
					continue
				}
				for _, spec := range gd.Specs {
					for _, id := range spec.(*ast.ValueSpec).Names {
						if id.Name == "_" {
							continue
						}
						obj := l.info.Defs[id].(*types.Var)
						zero := l.zero(id, obj.Type())
						if l.escaped[obj] {
							nextID++
							hid := fmt.Sprintf("-1.%d", nextID)
							l.heapID[obj] = hid
							l.prog.Heap[hid] = zero
							l.prog.HeapNames[hid] = l.qualified(obj)
							continue
						}
						l.prog.Globals = append(l.prog.Globals, &Global{Name: l.qualified(obj), Init: zero, Pos: l.fset.Position(id.Pos()), Type: types.TypeString(obj.Type(), types.RelativeTo(l.pkg))})
					}
				}
			}
		}
	}
	// Initialisers run before anything else, in one goroutine: imported
	// packages first.
	b := l.newFunc("$init", nil)
	for _, u := range l.units {
		for _, in := range u.inits {
			b.pos(in.Rhs)
			if len(in.Lhs) != 1 {
				l.fail(in.Rhs, "a multi-value package-level initialiser")
			}
			if in.Lhs[0].Name() == "_" {
				continue
			}
			b.store(b.varLoc(in.Lhs[0], in.Rhs), b.exprTo(in.Rhs, in.Lhs[0].Type()))
		}
		for _, fd := range inits[u] {
			b.block(fd.Body)
		}
	}
	b.finish(nil)

	l.prog.API = !hasMain
	if hasMain {
		l.need("main")
	}
	// Invariants and, in API mode, actions.
	var alts []Alt
	for _, name := range sortedKeys(l.decls) {
		fd := l.decls[name]
		if fd.Recv != nil || l.info.Defs[fd.Name].Pkg() != l.pkg {
			continue
		}
		sig := l.info.Defs[fd.Name].Type().(*types.Signature)
		isBool := sig.Params().Len() == 0 && sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), types.Typ[types.Bool])
		if isBool && (fd.Name.IsExported() || strings.HasPrefix(fd.Name.Name, "invariant")) {
			l.invariant(fd)
			continue
		}
		if !hasMain && fd.Name.IsExported() {
			l.need(name)
			alts = append(alts, l.alternatives(fd, sig)...)
		}
	}
	if !hasMain {
		if len(alts) == 0 {
			l.fail(l.units[len(l.units)-1].files[0].Name, "this package: it has no func main and no exported functions to call")
		}
		f := &Func{Name: "$caller", Exit: -1}
		f.Instrs = []*Instr{{Op: OpPick, Alts: alts, Next: 0, Else: -1, Label: "caller", Desc: "call any exported function"}}
		if l.opts.Calls > 0 {
			// Each caller stops after a fixed number of calls.
			f.Locals = []LocalVar{{Name: "calls", Zero: 0}}
			f.Instrs = []*Instr{
				{Op: OpIf, X: Bin{"<", Local{"calls"}, Const{l.opts.Calls}}, Next: 1, Else: 3, Label: "caller_more"},
				{Op: OpAssign, Dst: "calls", X: Bin{"+", Local{"calls"}, Const{1}}, Next: 2, Else: -1, Label: "caller_count"},
				{Op: OpPick, Alts: alts, Next: 0, Else: -1, Label: "caller", Desc: "call any exported function"},
				{Op: OpRet, Next: 4, Else: -1, Label: "caller_done"},
			}
		}
		l.prog.Funcs[f.Name] = f
		l.prog.Order = append(l.prog.Order, f.Name)
		for _, in := range f.Instrs {
			l.prog.Labels[in.Label] = in
		}
	}
	// Functions are translated as they are needed. The functions that pick
	// an interface method's implementation come last, when every type that
	// can be in an interface is known; building them can need more
	// functions, so repeat until nothing changes.
	for {
		for len(l.pending) > 0 {
			name := l.pending[0]
			l.pending = l.pending[1:]
			l.lowerDecl(name)
		}
		before := len(l.boxed)
		for _, d := range l.dispatchers {
			if d.built != len(l.boxed)+1 {
				l.buildDispatcher(d)
				d.built = len(l.boxed) + 1
			}
		}
		if len(l.pending) == 0 && len(l.boxed) == before {
			allBuilt := true
			for _, d := range l.dispatchers {
				if d.built != len(l.boxed)+1 {
					allBuilt = false
				}
			}
			if allBuilt {
				break
			}
		}
	}
}

func (l *lowerer) alternatives(fd *ast.FuncDecl, sig *types.Signature) []Alt {
	combos := [][]Value{nil}
	shown := map[string]string{}
	for i := 0; i < sig.Params().Len(); i++ {
		var domain []Value
		switch t := sig.Params().At(i).Type().Underlying().(type) {
		case *types.Basic:
			switch {
			case t.Info()&types.IsInteger != 0:
				for _, n := range l.opts.Ints {
					domain = append(domain, n)
				}
			case t.Info()&types.IsBoolean != 0:
				domain = []Value{false, true}
			case t.Info()&types.IsString != 0:
				for _, s := range l.opts.Strings {
					v := strSeq(s)
					shown[keyOf(v)] = strconv.Quote(s)
					domain = append(domain, v)
				}
			}
		}
		if domain == nil {
			l.fail(fd.Type.Params, "the exported function %s as an action: its parameter %s has type %s, and only int, bool and string parameters can be enumerated",
				fd.Name.Name, sig.Params().At(i).Name(), sig.Params().At(i).Type())
		}
		var next [][]Value
		for _, c := range combos {
			for _, v := range domain {
				next = append(next, append(append([]Value(nil), c...), v))
			}
		}
		combos = next
	}
	var alts []Alt
	for _, c := range combos {
		parts := make([]string, len(c))
		for i, v := range c {
			parts[i] = fmt.Sprint(v)
			if text, ok := shown[keyOf(v)]; ok {
				parts[i] = text
			}
		}
		alts = append(alts, Alt{Fn: fd.Name.Name, Args: c, Show: fd.Name.Name + "(" + strings.Join(parts, ", ") + ")"})
	}
	return alts
}

func (l *lowerer) invariant(fd *ast.FuncDecl) {
	if len(fd.Body.List) != 1 {
		l.fail(fd, "the invariant %s: an invariant must be a single return statement", fd.Name.Name)
	}
	ret, ok := fd.Body.List[0].(*ast.ReturnStmt)
	if !ok {
		l.fail(fd, "the invariant %s: an invariant must be a single return statement", fd.Name.Name)
	}
	b := l.newFunc("$inv", nil)
	b.inv = true
	cond := b.expr(ret.Results[0])
	b.checks = nil
	if len(b.fn.Instrs) > 0 {
		l.fail(ret, "the rule %s: it must be one expression that only reads package-level variables, with no function calls", fd.Name.Name)
	}
	l.prog.Invariants = append(l.prog.Invariants, &Invariant{Name: fd.Name.Name, Cond: cond, Pos: l.fset.Position(fd.Pos())})
}

func (l *lowerer) funcName(f *types.Func) string {
	f = f.Origin()
	sig := f.Type().(*types.Signature)
	if recv := sig.Recv(); recv != nil {
		t := recv.Type()
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		if n, ok := t.(*types.Named); ok {
			return l.qualified(n.Obj()) + "." + f.Name()
		}
	}
	return l.qualified(f)
}

func (l *lowerer) need(name string) {
	if _, done := l.prog.Funcs[name]; done {
		return
	}
	l.prog.Funcs[name] = nil // reserved
	l.pending = append(l.pending, name)
}

func (l *lowerer) lowerDecl(name string) {
	fd := l.decls[name]
	b := l.newFunc(name, nil)
	if inst := l.instances[name]; inst != nil {
		fd = l.decls[inst.decl]
		b.env = inst.env
	}
	b.atomic = l.isAtomic(name)
	if fd.Recv != nil {
		for _, f := range fd.Recv.List {
			for _, id := range f.Names {
				b.param(id)
			}
			if len(f.Names) == 0 {
				b.fn.Params = append(b.fn.Params, b.temp(0))
			}
		}
	}
	b.sig = substType(l.info.Defs[fd.Name].Type(), b.env).(*types.Signature)
	b.signature(fd.Type)
	b.block(fd.Body)
	b.finish(fd.Body)
}

// marker is the note a stand-in function carries in place of a body:
// "not supported", "intrinsic" (the translator has its own version) or
// "in place" (the function rearranges its first argument).
func marker(fd *ast.FuncDecl) string {
	if fd.Body == nil || len(fd.Body.List) != 1 {
		return ""
	}
	es, ok := fd.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return ""
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return ""
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || !strings.HasPrefix(lit.Value, `"gotlaplus: `) {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(lit.Value, `"gotlaplus: `), `"`)
}

// ---- escape analysis ----

// findEscapes marks the variables that must live on the heap: those a
// closure captures and those whose address is taken, including by a call to
// a method with a pointer receiver.
func (l *lowerer) findEscapes(file *ast.File) {
	mark := func(e ast.Expr) {
		if v := l.rootVar(e); v != nil {
			l.escaped[v] = true
		}
	}
	called := map[*ast.SelectorExpr]bool{}
	var visit func(n ast.Node, lits []*ast.FuncLit) bool
	walk := func(n ast.Node, lits []*ast.FuncLit) {
		ast.Inspect(n, func(n ast.Node) bool { return visit(n, lits) })
	}
	syncRecv := func(call *ast.CallExpr) ast.Expr {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			if s := l.info.Selections[sel]; s != nil && s.Kind() == types.MethodVal && isSyncType(methodOwner(s)) {
				if _, isPtr := l.info.Types[sel.X].Type.Underlying().(*types.Pointer); !isPtr {
					return sel.X
				}
			}
		}
		return nil
	}
	visit = func(n ast.Node, lits []*ast.FuncLit) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			walk(n.Body, append(lits, n))
			return false
		case *ast.Ident:
			v, ok := l.info.Uses[n].(*types.Var)
			if !ok || v.IsField() || isGlobal(v) {
				return true
			}
			for _, lit := range lits {
				if v.Pos() < lit.Pos() || v.Pos() > lit.End() {
					l.escaped[v] = true
				}
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				mark(n.X)
			}
		case *ast.SliceExpr:
			if _, isArray := l.info.Types[n.X].Type.Underlying().(*types.Array); isArray {
				mark(n.X) // the slice points into the array
			}
		case *ast.GoStmt:
			if r := syncRecv(n.Call); r != nil {
				mark(r)
			}
		case *ast.DeferStmt:
			if r := syncRecv(n.Call); r != nil {
				mark(r)
			}
		case *ast.SelectorExpr:
			// A method of a sync object used as a value, such as wg.Done,
			// needs the object's address.
			if s := l.info.Selections[n]; s != nil && s.Kind() == types.MethodVal && !called[n] && isSyncType(methodOwner(s)) {
				if _, isPtr := l.info.Types[n.X].Type.Underlying().(*types.Pointer); !isPtr {
					mark(n.X)
				}
			}
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			called[sel] = true
			if s := l.info.Selections[sel]; s != nil && s.Kind() == types.MethodVal && sel.Sel.Name == "RLocker" && isSyncType(methodOwner(s)) {
				if _, isPtr := l.info.Types[sel.X].Type.Underlying().(*types.Pointer); !isPtr {
					mark(sel.X)
				}
			}
			s := l.info.Selections[sel]
			if s == nil || s.Kind() != types.MethodVal || isSyncType(methodOwner(s)) {
				return true
			}
			sig := s.Obj().Type().(*types.Signature)
			if _, ptrRecv := sig.Recv().Type().(*types.Pointer); ptrRecv {
				if _, isPtr := l.info.Types[sel.X].Type.Underlying().(*types.Pointer); !isPtr {
					mark(sel.X)
				}
			}
		}
		return true
	}
	walk(file, nil)
}

// rootVar is the variable an addressable expression lives in, or nil when
// it is reached through a pointer.
func (l *lowerer) rootVar(e ast.Expr) *types.Var {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return l.rootVar(e.X)
	case *ast.Ident:
		v, _ := l.info.Uses[e].(*types.Var)
		return v
	case *ast.SelectorExpr:
		if _, isPtr := l.info.Types[e.X].Type.Underlying().(*types.Pointer); isPtr {
			return nil
		}
		return l.rootVar(e.X)
	case *ast.IndexExpr:
		switch l.info.Types[e.X].Type.Underlying().(type) {
		case *types.Array, *types.Basic:
			return l.rootVar(e.X)
		}
	}
	return nil
}

// methodOwner is the type a selected method is declared on, which differs
// from the selector's operand when the method is promoted.
func methodOwner(s *types.Selection) types.Type {
	if fn, ok := s.Obj().(*types.Func); ok {
		if recv := fn.Type().(*types.Signature).Recv(); recv != nil {
			return recv.Type()
		}
	}
	return s.Recv()
}

// lockerCall lowers l.Lock() or l.Unlock() on a sync.Locker: whichever
// lock the value holds.
func (b *fb) lockerCall(sel *ast.SelectorExpr, e *ast.CallExpr) {
	x := b.temp(nilIface())
	b.emit(&Instr{Op: OpAssign, Dst: x, X: b.expr(sel.X)})
	lock := &Loc{Kind: LPtr, Ptr: Field{Local{x}, "val"}}
	read := map[string]string{"Lock": "RLock", "Unlock": "RUnlock"}[sel.Sel.Name]
	var ends []int
	branch := func(tag string, body func()) {
		br := b.emit(&Instr{Op: OpIf, X: Bin{"==", Field{Local{x}, "type"}, Const{tag}}})
		body()
		ends = append(ends, b.emit(&Instr{Op: OpJump}))
		b.fn.Instrs[br].Else = b.here()
	}
	branch("*sync.Mutex", func() { b.syncCall(lock, "Mutex", sel.Sel.Name, e) })
	branch("*sync.RWMutex", func() { b.syncCall(lock, "RWMutex", sel.Sel.Name, e) })
	branch("*sync.rlocker", func() { b.syncCall(lock, "RWMutex", read, e) })
	b.invoke(Local{x}, b.typeOf(sel.X), sel.Sel.Name, nil, nil, e)
	b.patch(ends, b.here())
}

// syncLoc is the location of the sync object a method call acts on.
func (b *fb) syncLoc(sel *ast.SelectorExpr) *Loc {
	index := b.l.info.Selections[sel].Index()
	if len(index) == 1 {
		return b.base(sel.X)
	}
	l := b.fieldLoc(sel.X, index[:len(index)-1])
	if _, isPtr := methodOwner(b.l.info.Selections[sel]).(*types.Pointer); isPtr {
		// An embedded *sync.X would need one more step; embedded values are
		// the usual case.
		cur := b.typeOf(sel.X)
		for _, i := range index[:len(index)-1] {
			st := cur.Underlying()
			if p, ok := st.(*types.Pointer); ok {
				st = p.Elem().Underlying()
			}
			cur = st.(*types.Struct).Field(i).Type()
		}
		if _, fieldPtr := cur.Underlying().(*types.Pointer); fieldPtr {
			return b.deref(b.load(l, Ptr{}))
		}
	}
	return l
}

func isSyncType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "sync"
}

func syncName(t types.Type) string {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := t.(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "sync" {
		return n.Obj().Name()
	}
	return ""
}

// plainKey reports whether a type can be a map key in the translation:
// anything comparable that TLC can use as an argument of a function.
func plainKey(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Info()&(types.IsInteger|types.IsString|types.IsBoolean|types.IsFloat) != 0
	case *types.Pointer, *types.Chan, *types.Interface:
		return true
	case *types.Array:
		return plainKey(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !plainKey(u.Field(i).Type()) {
				return false
			}
		}
		return true
	}
	return false
}

// zero is the zero value of a type, and fails for types the translator does
// not model.
func (l *lowerer) zero(at ast.Node, t types.Type) Value {
	if _, generic := t.(*types.TypeParam); generic {
		l.fail(at, "this use of a type parameter")
	}
	switch syncName(t) {
	case "Mutex":
		if _, ptr := t.(*types.Pointer); !ptr {
			return false
		}
	case "WaitGroup", "Once":
		if _, ptr := t.(*types.Pointer); !ptr {
			return 0
		}
	case "RWMutex":
		if _, ptr := t.(*types.Pointer); !ptr {
			return Rec{Keys: []string{"w", "r", "want"}, Vals: []Value{false, 0, 0}}
		}
	case "Cond":
		if _, ptr := t.(*types.Pointer); !ptr {
			return Rec{Keys: []string{"L", "waiters"}, Vals: []Value{nilIface(), Seq{}}}
		}
	case "Locker":
		return nilIface()
	case "":
	default:
		l.fail(at, "the type sync.%s", syncName(t))
	}
	if n, ok := t.(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "time" && n.Obj().Name() == "Duration" {
		return 0
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsInteger != 0:
			return 0
		case u.Info()&types.IsBoolean != 0:
			return false
		case u.Info()&types.IsString != 0:
			return Seq{} // a string is a sequence of bytes
		case u.Info()&types.IsFloat != 0:
			return ratValue(0, 1)
		}
	case *types.Struct:
		r := Rec{}
		for i := 0; i < u.NumFields(); i++ {
			r.Keys = append(r.Keys, u.Field(i).Name())
			r.Vals = append(r.Vals, l.zero(at, u.Field(i).Type()))
		}
		return r
	case *types.Pointer:
		return Ptr{}
	case *types.Slice:
		return nilSlice()
	case *types.Array:
		s := make(Seq, u.Len())
		for i := range s {
			s[i] = l.zero(at, u.Elem())
		}
		return s
	case *types.Chan:
		return Chan{}
	case *types.Interface:
		return nilIface()
	case *types.Signature:
		return nilFunc()
	case *types.Map:
		if !plainKey(u.Key()) {
			l.fail(at, "a map with keys of type %s", types.TypeString(u.Key(), types.RelativeTo(l.pkg)))
		}
		l.zero(at, u.Elem())
		return Ptr{} // a map variable refers to a heap object; nil until made
	}
	l.fail(at, "the type %s", types.TypeString(t, types.RelativeTo(l.pkg)))
	return nil
}

// ---- function builder ----

type loop struct {
	label     string
	brk, cont []int // instructions whose Next must be patched
	isSwitch  bool
}

type fb struct {
	l       *lowerer
	fn      *Func
	names   map[types.Object]string
	used    map[string]bool
	temps   int
	cur     token.Position
	src     string
	checks  []Guard
	loops   []*loop
	inv     bool
	named   []*types.Var // named results
	sig     *types.Signature
	wrapArg ast.Expr                        // the %w operand fmt.Errorf is formatting
	env     map[*types.TypeParam]types.Type // type arguments of the generic copy being translated
	// sliceParams are the parameters that are slices. Go shares a slice's
	// elements with the caller; the model copies them.
	sliceParams map[string]bool
	atomic      bool           // the function runs as one step
	labels      map[string]int // where each labelled statement starts
	gotos       []pendingGoto
}

type pendingGoto struct {
	at    int
	label string
	node  ast.Node
}

func (l *lowerer) newFunc(name string, outer *fb) *fb {
	b := &fb{l: l, fn: &Func{Name: name, Exit: -1}, names: map[types.Object]string{}, used: map[string]bool{"pc": true, "defers": true, "ret": true}}
	if name != "$inv" {
		if l.prog.Funcs[name] == nil {
			l.prog.Order = append(l.prog.Order, name)
		}
		l.prog.Funcs[name] = b.fn
	}
	return b
}

func (b *fb) pos(n ast.Node) {
	b.cur = b.l.fset.Position(n.Pos())
	if lines := b.l.lines[b.cur.Filename]; b.cur.Line-1 < len(lines) {
		b.src = strings.TrimSpace(lines[b.cur.Line-1])
	}
}

func (b *fb) here() int { return len(b.fn.Instrs) }

func (b *fb) emit(in *Instr) int {
	in.Pos, in.Src = b.cur, b.src
	in.Next = len(b.fn.Instrs) + 1
	if in.Op != OpIf && in.Op != OpSelect {
		in.Else = -1
	}
	in.Checks, b.checks = b.checks, nil
	in.Atomic = b.atomic
	if in.Op == OpCall && in.Fn != "" && b.l.isAtomic(in.Fn) && len(in.Args) > 0 {
		in.AtomicCall = true
		if !b.l.onestep[in.Fn] {
			in.Loc = &Loc{Kind: LPtr, Ptr: in.Args[0]}
		}
	}
	b.fn.Instrs = append(b.fn.Instrs, in)
	return len(b.fn.Instrs) - 1
}

func (b *fb) declare(name string, zero Value) string {
	unique := name
	for n := 2; b.used[unique]; n++ {
		unique = fmt.Sprintf("%s_%d", name, n)
	}
	b.used[unique] = true
	b.fn.Locals = append(b.fn.Locals, LocalVar{Name: unique, Zero: zero})
	return unique
}

func (b *fb) temp(zero Value) string {
	b.temps++
	return b.declare(fmt.Sprintf("t%d", b.temps), zero)
}

// local declares the variable an identifier defines and returns its name.
// An escaped variable's local holds a pointer to its heap cell.
func (b *fb) local(id *ast.Ident) (name string, obj types.Object) {
	obj = b.l.info.Defs[id]
	if obj == nil {
		obj = b.l.info.Uses[id]
	}
	var zero Value = Ptr{}
	if !b.l.escaped[obj] {
		zero = b.zero(id, obj.Type())
	}
	name = b.declare(id.Name, zero)
	b.names[obj] = name
	return name, obj
}

// define gives a newly declared variable its first value.
func (b *fb) define(id *ast.Ident, v Expr) {
	if id.Name == "_" {
		return
	}
	name, obj := b.local(id)
	if b.l.escaped[obj] {
		b.emit(&Instr{Op: OpNew, Dst: name, X: v})
		return
	}
	b.emit(&Instr{Op: OpAssign, Dst: name, X: v})
}

func (b *fb) param(id *ast.Ident) {
	if id.Name == "_" {
		b.fn.Params = append(b.fn.Params, b.temp(0))
		return
	}
	obj := b.l.info.Defs[id]
	if !b.l.escaped[obj] {
		name, _ := b.local(id)
		b.fn.Params = append(b.fn.Params, name)
		if _, isSlice := substType(obj.Type(), b.env).Underlying().(*types.Slice); isSlice {
			if b.sliceParams == nil {
				b.sliceParams = map[string]bool{}
			}
			b.sliceParams[name] = true
		}
		return
	}
	// The argument arrives by value and moves to a heap cell at once.
	in := b.declare(id.Name+"_arg", b.zero(id, obj.Type()))
	b.fn.Params = append(b.fn.Params, in)
	name, _ := b.local(id)
	b.pos(id)
	b.emit(&Instr{Op: OpNew, Dst: name, X: Local{in}})
}

func (b *fb) signature(ft *ast.FuncType) {
	if b.sig != nil {
		for i := 0; i < b.sig.Results().Len(); i++ {
			b.fn.ZeroRets = append(b.fn.ZeroRets, b.zero(ft, b.sig.Results().At(i).Type()))
		}
	}
	for _, f := range ft.Params.List {
		for _, id := range f.Names {
			b.param(id)
		}
		if len(f.Names) == 0 {
			b.fn.Params = append(b.fn.Params, b.temp(0))
		}
	}
	if ft.Results != nil {
		for _, f := range ft.Results.List {
			n := len(f.Names)
			if n == 0 {
				n = 1
			}
			b.fn.Results += n
			for _, id := range f.Names {
				if id.Name == "_" {
					b.l.fail(id, "a blank named result")
				}
				b.pos(id)
				b.define(id, Const{b.zero(id, b.l.info.Defs[id].Type())})
				b.named = append(b.named, b.l.info.Defs[id].(*types.Var))
			}
		}
	}
}

// finish ends the function with a return and gives every instruction its
// label.
func (b *fb) finish(body *ast.BlockStmt) {
	if body != nil {
		b.cur.Line = b.l.fset.Position(body.Rbrace).Line
		b.src = "}"
	}
	b.emit(&Instr{Op: OpRet, Desc: "return"})
	for _, g := range b.gotos {
		target, ok := b.labels[g.label]
		if !ok {
			b.l.fail(g.node, "goto %s", g.label)
		}
		b.fn.Instrs[g.at].Next = target
	}
	if len(b.named) > 0 {
		// Named results are read after the deferred calls, which may have
		// changed them.
		b.fn.Exit = b.here()
		var args []Expr
		for _, v := range b.named {
			args = append(args, b.load(b.varLoc(v, body), b.zero(body, v.Type())))
		}
		b.emit(&Instr{Op: OpExit, Args: args})
	}
	b.compact()
	if b.fn.Name == "$inv" {
		return
	}
	b.fuseLoads()
	for _, in := range b.fn.Instrs {
		in.exprs(func(x Expr) {
			if r, ok := x.(Read); ok && r.Loc.shared() && (in.Op == OpAssign || in.Op == OpIf) {
				in.reads = true
			}
		})
	}
	seen := map[string]int{}
	for _, in := range b.fn.Instrs {
		base := fmt.Sprintf("%s_L%d", moduleName(strings.NewReplacer(".", "_", "$", "_").Replace(b.fn.Name)), in.Pos.Line)
		seen[base]++
		in.Label = base
		if n := seen[base]; n > 1 {
			in.Label = fmt.Sprintf("%s_%c", base, 'a'+n-1)
			if n > 26 {
				in.Label = fmt.Sprintf("%s_%d", base, n)
			}
		}
		b.l.prog.Labels[in.Label] = in
	}
}

// fuseLoads folds "t := load x" into the assignment or branch that follows
// when that is the only use of t, so that "v := count" and "if count != 2"
// are one step each. A store is never fused with a load: reading and
// writing shared memory are separate steps, which is what lets the search
// find lost updates.
func (b *fb) fuseLoads() {
	ins := b.fn.Instrs
	uses := map[string]int{}
	targets := map[int]int{}
	for _, in := range ins {
		in.exprs(func(x Expr) {
			if l, ok := x.(Local); ok {
				uses[l.Name]++
			}
		})
		targets[in.Next]++
		if in.Else >= 0 {
			targets[in.Else]++
		}
		for _, c := range in.Cases {
			targets[c.Next]++
		}
	}
	dead := map[string]bool{}
	changed := false
	for i, in := range ins {
		if in.Op != OpLoad || in.Ok != "" || !in.Loc.shared() || in.Next != i+1 || i+1 >= len(ins) {
			continue
		}
		next := ins[i+1]
		if (next.Op != OpAssign && next.Op != OpIf) || uses[in.Dst] != 1 || targets[i+1] != 1 || !strings.HasPrefix(in.Dst, "t") {
			continue
		}
		used, already := false, false
		walkExpr(next.X, func(x Expr) {
			if l, ok := x.(Local); ok && l.Name == in.Dst {
				used = true
			}
			if _, ok := x.(Read); ok {
				already = true
			}
		})
		if !used || already || len(next.Checks) > 0 {
			continue
		}
		next.X = substLocal(next.X, in.Dst, Read{in.Loc})
		next.Checks = in.Checks
		dead[in.Dst] = true
		in.Op, in.Loc, in.Checks, in.Dst = OpJump, nil, nil, ""
		changed = true
	}
	if !changed {
		return
	}
	var locals []LocalVar
	for _, l := range b.fn.Locals {
		if !dead[l.Name] {
			locals = append(locals, l)
		}
	}
	b.fn.Locals = locals
	b.compact()
}

// compact removes jumps by pointing their predecessors at their targets,
// then drops instructions nothing reaches.
func (b *fb) compact() {
	ins := b.fn.Instrs
	resolve := func(i int) int {
		for hops := 0; hops < len(ins) && i >= 0 && i < len(ins) && ins[i].Op == OpJump && ins[i].Next != i; hops++ {
			i = ins[i].Next
		}
		return i
	}
	for _, in := range ins {
		in.Next = resolve(in.Next)
		if in.Else >= 0 {
			in.Else = resolve(in.Else)
		}
		for c := range in.Cases {
			in.Cases[c].Next = resolve(in.Cases[c].Next)
		}
	}
	reach := make([]bool, len(ins))
	var walk func(i int)
	walk = func(i int) {
		if i < 0 || i >= len(ins) || reach[i] {
			return
		}
		reach[i] = true
		in := ins[i]
		if in.Op == OpSelect {
			for _, c := range in.Cases {
				walk(c.Next)
			}
			walk(in.Else)
			return
		}
		if in.Op != OpRet && in.Op != OpPanic && in.Op != OpExit {
			walk(in.Next)
		}
		walk(in.Else)
	}
	walk(resolve(0))
	if b.fn.Exit >= 0 {
		walk(b.fn.Exit)
	}
	index := make([]int, len(ins)+1)
	var kept []*Instr
	for i, in := range ins {
		index[i] = len(kept)
		if reach[i] {
			kept = append(kept, in)
		}
	}
	index[len(ins)] = len(kept)
	first := resolve(0)
	if len(kept) > 0 && index[first] != 0 {
		// Keep the entry point at index 0.
		kept = append([]*Instr{{Op: OpJump, Next: -2, Else: -1, Pos: ins[first].Pos, Src: ins[first].Src}}, kept...)
		for i := range index {
			index[i]++
		}
		kept[0].Next = first
	}
	fix := func(i int) int {
		if i < 0 || i > len(ins) {
			return i
		}
		return index[i]
	}
	for _, in := range kept {
		in.Next = fix(in.Next)
		in.Else = fix(in.Else)
		for c := range in.Cases {
			in.Cases[c].Next = fix(in.Cases[c].Next)
		}
	}
	b.fn.Exit = fix(b.fn.Exit)
	b.fn.Instrs = kept
}

// ---- locations ----

func (b *fb) varLoc(v *types.Var, at ast.Node) *Loc {
	if isGlobal(v) {
		if id, ok := b.l.heapID[v]; ok {
			return &Loc{Kind: LPtr, Ptr: Const{Ptr{ID: id}}}
		}
		return &Loc{Kind: LGlobal, Name: b.l.qualified(v)}
	}
	name, ok := b.names[v]
	if !ok {
		b.l.fail(at, "the use of %s here", v.Name())
	}
	if b.l.escaped[v] {
		return &Loc{Kind: LPtr, Ptr: Local{name}}
	}
	return &Loc{Kind: LLocal, Name: name}
}

func (b *fb) loc(e ast.Expr) *Loc {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return b.loc(e.X)
	case *ast.Ident:
		v, ok := b.l.info.Uses[e].(*types.Var)
		if !ok {
			v, ok = b.l.info.Defs[e].(*types.Var)
		}
		if !ok {
			b.l.fail(e, "%s as a variable", e.Name)
		}
		return b.varLoc(v, e)
	case *ast.SelectorExpr:
		sel := b.l.info.Selections[e]
		if v, isVar := b.l.info.Uses[e.Sel].(*types.Var); sel == nil && isVar {
			return b.varLoc(v, e)
		}
		if sel == nil || sel.Kind() != types.FieldVal {
			b.l.fail(e, "the selector %s", e.Sel.Name)
		}
		return b.fieldLoc(e.X, sel.Index())
	case *ast.IndexExpr:
		switch u := b.typeOf(e.X).Underlying().(type) {
		case *types.Array, *types.Basic:
		case *types.Slice:
			return b.elemLoc(b.held(b.expr(e.X)), b.expr(e.Index))
		case *types.Map:
			m := b.expr(e.X)
			return &Loc{Kind: LPtr, Ptr: m, Map: true, Path: []PathElem{{Key: b.exprTo(e.Index, u.Key()), Zero: b.zero(e, u.Elem())}}}
		default:
			b.l.fail(e, "indexing a %s", b.typeOf(e.X))
		}
		base := b.base(e.X)
		i := b.expr(e.Index)
		return &Loc{Kind: base.Kind, Name: base.Name, Ptr: base.Ptr, Map: base.Map, Path: append(append([]PathElem(nil), base.Path...), PathElem{Index: i})}
	case *ast.StarExpr:
		return b.deref(b.expr(e.X))
	}
	b.l.fail(e, "this expression as a place to read or write")
	return nil
}

// fieldLoc is the location of the field reached from x by a path of field
// indexes, which is longer than one when the field is promoted from an
// embedded struct. Embedded pointers are followed.
func (b *fb) fieldLoc(x ast.Expr, index []int) *Loc {
	l := b.base(x)
	cur := b.typeOf(x)
	for k, i := range index {
		st := cur.Underlying()
		if p, ok := st.(*types.Pointer); ok {
			st = p.Elem().Underlying()
		}
		field := st.(*types.Struct).Field(i)
		l = &Loc{Kind: l.Kind, Name: l.Name, Ptr: l.Ptr, Map: l.Map, Path: append(append([]PathElem(nil), l.Path...), PathElem{Field: field.Name()})}
		cur = field.Type()
		if _, isPtr := cur.Underlying().(*types.Pointer); isPtr && k < len(index)-1 {
			l = b.deref(b.load(l, Ptr{}))
		}
	}
	return l
}

// base is the location a selector or index applies to: through the pointer
// when X is one.
func (b *fb) base(x ast.Expr) *Loc {
	if _, isPtr := b.typeOf(x).Underlying().(*types.Pointer); isPtr {
		return b.deref(b.expr(x))
	}
	return b.loc(x)
}

func (b *fb) deref(p Expr) *Loc {
	if _, known := p.(Const); !known && !b.inv {
		b.checks = append(b.checks, Guard{Cond: Bin{"!=", p, Const{Ptr{}}}, Msg: "invalid memory address or nil pointer dereference"})
	}
	return &Loc{Kind: LPtr, Ptr: p}
}

// addr is a pointer to an addressable expression.
func (b *fb) addr(e ast.Expr) Expr {
	l := b.loc(e)
	if l.Kind != LPtr {
		b.l.fail(e, "taking the address of this expression")
	}
	if len(l.Path) == 0 {
		return l.Ptr
	}
	return PtrAdd{X: l.Ptr, Path: l.Path}
}

// load reads a location into a pure expression, emitting a Load when the
// location is shared.
func (b *fb) load(l *Loc, zero Value) Expr {
	b.boundsChecks(l)
	if b.inv {
		return Read{l}
	}
	if l.Kind == LLocal {
		var x Expr = Local{l.Name}
		for _, p := range l.Path {
			if p.Field != "" {
				x = Field{x, p.Field}
			} else {
				x = Index{x, p.Index}
			}
		}
		return x
	}
	t := b.temp(zero)
	b.emit(&Instr{Op: OpLoad, Dst: t, Loc: l})
	return Local{t}
}

func (b *fb) store(l *Loc, v Expr) {
	if l.Map {
		b.checks = append(b.checks, Guard{Cond: Bin{"!=", l.Ptr, Const{Ptr{}}}, Msg: "assignment to entry in nil map"})
	}
	b.boundsChecks(l)
	if l.Kind == LLocal && len(l.Path) == 0 {
		b.emit(&Instr{Op: OpAssign, Dst: l.Name, X: v})
		return
	}
	b.emit(&Instr{Op: OpStore, Loc: l, X: v})
}

// boundsChecks adds an index-in-range check for each index on the path.
func (b *fb) boundsChecks(l *Loc) {
	if b.inv {
		return
	}
	for i, p := range l.Path {
		if p.Index == nil || p.Raw {
			continue
		}
		prefix := &Loc{Kind: l.Kind, Name: l.Name, Ptr: l.Ptr, Path: l.Path[:i]}
		var seq Expr = Read{prefix}
		if l.Kind == LLocal {
			seq = Local{l.Name}
			for _, q := range l.Path[:i] {
				if q.Field != "" {
					seq = Field{seq, q.Field}
				} else {
					seq = Index{seq, q.Index}
				}
			}
		}
		b.checks = append(b.checks, Guard{
			Cond: Bin{"&&", Bin{">=", p.Index, Const{0}}, Bin{"<", p.Index, Len{seq}}},
			Msg:  "index out of range",
		})
	}
}

// ---- expressions ----

func (b *fb) constValue(e ast.Expr) (Value, bool) {
	tv := b.l.info.Types[e]
	if tv.Value == nil {
		return nil, false
	}
	if basic, ok := tv.Type.Underlying().(*types.Basic); ok && basic.Info()&types.IsFloat != 0 {
		// A float is an exact fraction.
		f := constant.ToFloat(b.exactConst(e))
		n, ok1 := constant.Int64Val(constant.Num(f))
		d, ok2 := constant.Int64Val(constant.Denom(f))
		if f.Kind() != constant.Float && f.Kind() != constant.Int || !ok1 || !ok2 || n > 1<<30 || n < -(1<<30) || d > 1<<30 {
			b.l.fail(e, "this floating-point constant (it does not fit a small exact fraction)")
		}
		return ratValue(int(n), int(d)), true
	}
	switch tv.Value.Kind() {
	case constant.Bool:
		return constant.BoolVal(tv.Value), true
	case constant.String:
		return constant.StringVal(tv.Value), true
	case constant.Int:
		n, ok := constant.Int64Val(tv.Value)
		if !ok {
			b.l.fail(e, "an integer constant this large")
		}
		return int(n), true
	}
	b.l.fail(e, "a %s constant", tv.Type)
	return nil, false
}

// exactConst is the value of a constant expression before it is rounded to
// a float64: 0.1 is one tenth, not the nearest binary fraction.
func (b *fb) exactConst(e ast.Expr) constant.Value {
	rounded := b.l.info.Types[e].Value
	switch e := e.(type) {
	case *ast.ParenExpr:
		return b.exactConst(e.X)
	case *ast.BasicLit:
		if e.Kind == token.FLOAT || e.Kind == token.INT {
			return constant.MakeFromLiteral(e.Value, e.Kind, 0)
		}
	case *ast.UnaryExpr:
		if e.Op == token.SUB || e.Op == token.ADD {
			return constant.UnaryOp(e.Op, b.exactConst(e.X), 0)
		}
	case *ast.BinaryExpr:
		switch e.Op {
		case token.ADD, token.SUB, token.MUL, token.QUO:
			x, y := constant.ToFloat(b.exactConst(e.X)), constant.ToFloat(b.exactConst(e.Y))
			if x.Kind() == constant.Unknown || y.Kind() == constant.Unknown || (e.Op == token.QUO && constant.Sign(y) == 0) {
				return rounded
			}
			return constant.BinaryOp(x, e.Op, y)
		}
	case *ast.CallExpr:
		if b.l.info.Types[e.Fun].IsType() && len(e.Args) == 1 && b.l.info.Types[e.Args[0]].Value != nil {
			return b.exactConst(e.Args[0])
		}
	}
	return rounded
}

func (b *fb) zeroOf(e ast.Expr) Value { return b.zero(e, b.typeOf(e)) }

func (b *fb) expr(e ast.Expr) Expr {
	if v, ok := b.constValue(e); ok {
		if text, isString := v.(string); isString {
			return StrLit{text}
		}
		return Const{v}
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return b.expr(e.X)
	case *ast.Ident:
		if e.Name == "nil" {
			return Const{b.zeroOf(e)}
		}
		if fn, isFn := b.l.info.Uses[e].(*types.Func); isFn {
			return b.funcValue(fn, e)
		}
		if _, isVar := b.l.info.Uses[e].(*types.Var); !isVar {
			b.l.fail(e, "%s as a value", e.Name)
		}
		return b.load(b.loc(e), b.zeroOf(e))
	case *ast.SelectorExpr:
		sel := b.l.info.Selections[e]
		switch {
		case sel != nil && sel.Kind() == types.FieldVal:
			if _, isPtr := b.typeOf(e.X).Underlying().(*types.Pointer); !isPtr && !b.addressable(e.X) && len(sel.Index()) == 1 {
				return Field{b.expr(e.X), e.Sel.Name} // a field of a temporary, such as f().x
			}
			return b.load(b.loc(e), b.zeroOf(e))
		case sel != nil && sel.Kind() == types.MethodVal:
			return b.methodValue(e)
		case sel == nil:
			switch obj := b.l.info.Uses[e.Sel].(type) {
			case *types.Var:
				return b.load(b.varLoc(obj, e), b.zeroOf(e))
			case *types.Func:
				return b.funcValue(obj, e)
			}
		}
		b.l.fail(e, "%s as a value", e.Sel.Name)
	case *ast.TypeAssertExpr:
		return b.assertExpr(e)
	case *ast.IndexExpr:
		if _, isMap := b.typeOf(e.X).Underlying().(*types.Map); isMap || isSlice(b.typeOf(e.X)) || b.addressable(e.X) {
			return b.load(b.loc(e), b.zeroOf(e))
		}
		x, i := b.expr(e.X), b.expr(e.Index)
		b.checks = append(b.checks, Guard{Cond: Bin{"&&", Bin{">=", i, Const{0}}, Bin{"<", i, Len{x}}}, Msg: "index out of range"})
		return Index{x, i}
	case *ast.StarExpr:
		return b.load(b.loc(e), b.zeroOf(e))
	case *ast.UnaryExpr:
		switch e.Op {
		case token.AND:
			if lit, ok := e.X.(*ast.CompositeLit); ok {
				t := b.temp(Ptr{})
				b.emit(&Instr{Op: OpNew, Dst: t, X: b.expr(lit)})
				return Local{t}
			}
			return b.addr(e.X)
		case token.NOT:
			return Un{"!", b.expr(e.X)}
		case token.SUB:
			if isFloat(b.typeOf(e.X)) {
				return Bin{"f-", Const{ratValue(0, 1)}, b.expr(e.X)}
			}
			return Un{"-", b.expr(e.X)}
		case token.ADD:
			return b.expr(e.X)
		case token.ARROW:
			t := b.temp(b.zeroOf(e))
			b.recv(e.X, t, "")
			return Local{t}
		}
		b.l.fail(e, "the operator %s", e.Op)
	case *ast.BinaryExpr:
		return b.binary(e)
	case *ast.CallExpr:
		rs := b.call(e, 1)
		return rs[0]
	case *ast.CompositeLit:
		return b.composite(e)
	case *ast.SliceExpr:
		return b.sliceExpr(e)
	case *ast.FuncLit:
		name, captured := b.closure(e)
		return MkRec{Keys: funcKeys, Vals: []Expr{Const{name}, MkSeq{captured}}}
	}
	b.l.fail(e, "this expression")
	return nil
}

func (b *fb) addressable(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return b.addressable(e.X)
	case *ast.Ident:
		_, ok := b.l.info.Uses[e].(*types.Var)
		return ok
	case *ast.SelectorExpr:
		sel := b.l.info.Selections[e]
		if _, isVar := b.l.info.Uses[e.Sel].(*types.Var); sel == nil && isVar {
			return true
		}
		if sel == nil || sel.Kind() != types.FieldVal {
			return false
		}
		if _, isPtr := b.typeOf(e.X).Underlying().(*types.Pointer); isPtr {
			return true
		}
		return b.addressable(e.X)
	case *ast.IndexExpr:
		return isSlice(b.typeOf(e.X)) || b.addressable(e.X)
	case *ast.StarExpr:
		return true
	}
	return false
}

func (b *fb) binary(e *ast.BinaryExpr) Expr {
	if e.Op == token.LAND || e.Op == token.LOR {
		x := b.expr(e.X)
		mark, nchecks, temps := b.here(), len(b.checks), b.temps
		y := b.expr(e.Y)
		if b.here() == mark && len(b.checks) == nchecks {
			return Bin{map[token.Token]string{token.LAND: "&&", token.LOR: "||"}[e.Op], x, y}
		}
		// The right operand reads memory or can fail, so it must only run
		// when the left one lets it.
		b.fn.Instrs, b.checks, b.temps = b.fn.Instrs[:mark], b.checks[:nchecks], temps
		t := b.temp(false)
		b.emit(&Instr{Op: OpAssign, Dst: t, X: x})
		var cond Expr = Local{t}
		if e.Op == token.LOR {
			cond = Un{"!", cond}
		}
		br := b.emit(&Instr{Op: OpIf, X: cond})
		y = b.expr(e.Y)
		b.emit(&Instr{Op: OpAssign, Dst: t, X: y})
		b.fn.Instrs[br].Else = b.here()
		return Local{t}
	}
	// nil takes its type from the other operand.
	isNil := func(x ast.Expr) bool {
		id, ok := x.(*ast.Ident)
		return ok && id.Name == "nil" && b.l.info.Types[x].IsNil()
	}
	var x, y Expr
	switch {
	case isNil(e.X) && isSlice(b.typeOf(e.Y)):
		x, y = Field{b.expr(e.Y), "arr"}, Const{Ptr{}} // a nil slice has no array
	case isNil(e.Y) && isSlice(b.typeOf(e.X)):
		x, y = Field{b.expr(e.X), "arr"}, Const{Ptr{}}
	case isNil(e.X):
		y = b.expr(e.Y)
		x = Const{b.zeroOf(e.Y)}
	case isNil(e.Y):
		x = b.expr(e.X)
		y = Const{b.zeroOf(e.X)}
	default:
		x, y = b.expr(e.X), b.expr(e.Y)
		tx, ty := b.typeOf(e.X), b.typeOf(e.Y)
		if types.IsInterface(tx) != types.IsInterface(ty) {
			x, y = b.conv(x, tx, ty), b.conv(y, ty, tx)
		}
	}
	if out := b.arith(e.Op.String(), x, y, b.typeOf(e.X), e); out != nil {
		return out
	}
	b.l.fail(e, "the operator %s", e.Op)
	return nil
}

// arith builds x op y for operands of type t, or returns nil for an
// operator it does not know.
func (b *fb) arith(op string, x, y Expr, t types.Type, at ast.Node) Expr {
	basic, _ := t.Underlying().(*types.Basic)
	switch {
	case basic != nil && basic.Info()&types.IsFloat != 0:
		switch op {
		case "==", "!=":
			return Bin{op, x, y} // fractions are kept in lowest terms
		case "+", "-", "*", "<", "<=", ">", ">=":
			return Bin{"f" + op, x, y}
		case "/":
			b.checks = append(b.checks, Guard{Cond: Bin{"!=", Field{y, "n"}, Const{0}}, Msg: "floating-point division by zero (gotlaplus has no infinity)"})
			return Bin{"f/", x, y}
		}
		return nil
	case basic != nil && basic.Info()&types.IsString != 0:
		switch op {
		case "+":
			return Bin{"++", x, y}
		case "<", "<=", ">", ">=":
			return Bin{"s" + op, x, y}
		}
	}
	switch op {
	case "+", "-", "*", "==", "!=", "<", "<=", ">", ">=":
		return Bin{op, x, y}
	case "/", "%":
		b.checks = append(b.checks, Guard{Cond: Bin{"!=", y, Const{0}}, Msg: "integer divide by zero"})
		return Bin{op, x, y}
	}
	return nil
}

func isFloat(t types.Type) bool {
	basic, ok := t.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsFloat != 0
}

func (b *fb) composite(e *ast.CompositeLit) Expr {
	return b.compositeOf(e, b.typeOf(e))
}

// compositeOf builds a literal of type t. In a slice, array or map of
// pointers the element type may be left out ({X: 1} for &T{X: 1}); such an
// element arrives here with a pointer type and is allocated.
func (b *fb) compositeOf(e *ast.CompositeLit, t types.Type) Expr {
	if _, isPtr := t.(*types.Pointer); !isPtr && syncName(t) != "" {
		return Const{b.zero(e, t)} // sync.Mutex{} and friends
	}
	if p, ok := t.Underlying().(*types.Pointer); ok && e.Type == nil {
		dst := b.temp(Ptr{})
		b.emit(&Instr{Op: OpNew, Dst: dst, X: b.compositeOf(e, p.Elem())})
		return Local{dst}
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		zero := b.zero(e, t).(Rec)
		vals := make([]Expr, len(zero.Keys))
		for i, v := range zero.Vals {
			vals[i] = Const{v}
		}
		for i, el := range e.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				name := kv.Key.(*ast.Ident).Name
				for k, key := range zero.Keys {
					if key == name {
						vals[k] = b.exprTo(kv.Value, u.Field(k).Type())
					}
				}
				continue
			}
			vals[i] = b.exprTo(el, u.Field(i).Type())
		}
		return MkRec{Keys: zero.Keys, Vals: vals}
	case *types.Map:
		b.zero(e, t) // refuses key types that cannot be translated
		var keys, vals []Expr
		for _, el := range e.Elts {
			kv := el.(*ast.KeyValueExpr)
			keys, vals = append(keys, b.exprTo(kv.Key, u.Key())), append(vals, b.exprTo(kv.Value, u.Elem()))
		}
		dst := b.temp(Ptr{})
		b.emit(&Instr{Op: OpNew, Dst: dst, X: MkMap{keys, vals}})
		return Local{dst}
	case *types.Slice, *types.Array:
		var elems []Expr
		for _, el := range e.Elts {
			if _, ok := el.(*ast.KeyValueExpr); ok {
				b.l.fail(el, "an indexed element in a slice or array literal")
			}
			elems = append(elems, b.exprTo(el, u.(interface{ Elem() types.Type }).Elem()))
		}
		if arr, ok := u.(*types.Array); ok {
			for int64(len(elems)) < arr.Len() {
				elems = append(elems, Const{b.zero(e, arr.Elem())})
			}
			return MkSeq{elems}
		}
		n := Const{len(elems)}
		return b.newSlice(MkSeq{elems}, n, n)
	}
	b.l.fail(e, "a literal of type %s", types.TypeString(t, types.RelativeTo(b.l.pkg)))
	return nil
}

// recv emits a receive from ch into dst (and ok).
func (b *fb) recv(ch ast.Expr, dst, ok string) {
	c := b.expr(ch)
	i := b.emit(&Instr{Op: OpSelect, Else: -1})
	b.fn.Instrs[i].Cases = []SelCase{{Ch: c, Dst: dst, Ok: ok, Next: i + 1, Zero: b.zero(ch, b.typeOf(ch).Underlying().(*types.Chan).Elem())}}
}

func pkgFunc(info *types.Info, call *ast.CallExpr) (pkg, name string) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", ""
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", ""
	}
	if pn, ok := info.Uses[id].(*types.PkgName); ok {
		return pn.Imported().Path(), sel.Sel.Name
	}
	return "", ""
}

// call lowers a call and returns its results as pure expressions.
func (b *fb) call(e *ast.CallExpr, want int) []Expr {
	info := b.l.info
	if b.inv {
		if r := b.ruleAtomicLoad(e); r != nil {
			return []Expr{r}
		}
	}
	if tv := info.Types[e.Fun]; tv.IsType() {
		target := substType(tv.Type, b.env)
		if b.isNil(e.Args[0]) {
			return []Expr{Const{b.zero(e, target)}} // []T(nil), (*T)(nil)
		}
		from, to := b.typeOf(e.Args[0]).Underlying(), target.Underlying()
		fb, ok1 := from.(*types.Basic)
		tb, ok2 := to.(*types.Basic)
		if ok1 && ok2 && fb.Info()&types.IsInteger != 0 && tb.Info()&types.IsInteger != 0 {
			return []Expr{b.expr(e.Args[0])}
		}
		if ok1 && ok2 && fb.Info()&types.IsFloat != 0 && tb.Info()&types.IsFloat != 0 {
			return []Expr{b.expr(e.Args[0])}
		}
		if ok1 && ok2 && fb.Info()&types.IsInteger != 0 && tb.Info()&types.IsFloat != 0 {
			return []Expr{MkRec{Keys: ratKeys, Vals: []Expr{b.expr(e.Args[0]), Const{1}}}}
		}
		if ok1 && ok2 && fb.Info()&types.IsFloat != 0 && tb.Info()&types.IsInteger != 0 {
			x := b.expr(e.Args[0])
			return []Expr{Bin{"/", Field{x, "n"}, Field{x, "d"}}} // truncates towards zero, as Go does
		}
		if types.IsInterface(target) {
			return []Expr{b.exprTo(e.Args[0], target)}
		}
		isText := func(t types.Type) bool {
			if basic, ok := t.(*types.Basic); ok {
				return basic.Info()&types.IsString != 0
			}
			if sl, ok := t.(*types.Slice); ok {
				elem, ok := sl.Elem().Underlying().(*types.Basic)
				return ok && (elem.Kind() == types.Byte || elem.Kind() == types.Rune)
			}
			return false
		}
		if isText(from) && isText(to) {
			// A string is a value and a []byte is a view onto an array, so
			// converting between them copies the bytes.
			x := b.expr(e.Args[0])
			_, fromSlice := from.(*types.Slice)
			_, toSlice := to.(*types.Slice)
			if fromSlice {
				x = b.contents(b.held(x))
			}
			if toSlice {
				x = b.newSlice(x, Len{x}, Len{x})
			}
			return []Expr{x}
		}
		if ok1 && ok2 && fb.Info()&types.IsInteger != 0 && tb.Info()&types.IsString != 0 {
			return []Expr{MkSeq{[]Expr{b.expr(e.Args[0])}}}
		}
		if types.Identical(from, to) {
			return []Expr{b.expr(e.Args[0])}
		}
		b.l.fail(e, "the conversion to %s", types.TypeString(target, types.RelativeTo(b.l.pkg)))
	}
	if id, ok := e.Fun.(*ast.Ident); ok {
		if _, builtin := info.Uses[id].(*types.Builtin); builtin {
			return b.builtin(id.Name, e)
		}
	}
	if pkg, name := pkgFunc(info, e); pkg != "" {
		if fn, isFn := info.Uses[e.Fun.(*ast.SelectorExpr).Sel].(*types.Func); isFn {
			if _, translated := b.l.decls[b.l.funcName(fn)]; translated {
				return b.userCall(e, fn, nil, want)
			}
			return b.library(pkg, name, e, want)
		}
	}
	if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
		if s := info.Selections[sel]; s != nil && s.Kind() == types.MethodVal {
			if owner := methodOwner(s); isSyncType(owner) {
				if syncName(owner) == "RWMutex" && sel.Sel.Name == "RLocker" {
					return []Expr{MkRec{Keys: ifaceKeys, Vals: []Expr{Const{"*sync.rlocker"}, b.syncAddr(sel)}}}
				}
				if syncName(owner) == "Locker" {
					b.lockerCall(sel, e)
					return make([]Expr, want)
				}
				b.syncCall(b.syncLoc(sel), syncName(owner), sel.Sel.Name, e)
				return make([]Expr, want)
			}
			recvT := substType(s.Recv(), b.env)
			if types.IsInterface(recvT) {
				return b.ifaceCall(sel, e, want)
			}
			fn := s.Obj().(*types.Func)
			if recvT != s.Recv() && types.IsInterface(methodOwner(s)) {
				// A method of a type parameter: now that the type is known,
				// call its own method.
				named := recvT
				if p, ok := named.(*types.Pointer); ok {
					named = p.Elem()
				}
				var pkg *types.Package
				if n, ok := named.(*types.Named); ok {
					pkg = n.Obj().Pkg()
				}
				obj, index, _ := types.LookupFieldOrMethod(recvT, true, pkg, sel.Sel.Name)
				concrete, ok := obj.(*types.Func)
				if !ok || len(index) != 1 {
					b.l.fail(e, "the call to %s on a type parameter", sel.Sel.Name)
				}
				return b.userCall(e, concrete, b.receiver(sel, concrete), want)
			}
			if recv := fn.Type().(*types.Signature).Recv(); recv != nil && types.IsInterface(recv.Type()) {
				// Promoted from an embedded interface field.
				index := s.Index()
				x := b.temp(nilIface())
				b.emit(&Instr{Op: OpAssign, Dst: x, X: b.load(b.fieldLoc(sel.X, index[:len(index)-1]), nilIface())})
				args := b.callArgs(e, fn.Type().(*types.Signature))
				rets, out := b.resultTemps(e)
				b.invoke(Local{x}, recv.Type(), sel.Sel.Name, args, rets, e)
				for len(out) < want {
					out = append(out, nil)
				}
				return out
			}
			return b.userCall(e, fn, b.receiver(sel, fn), want)
		}
	}
	if id, ok := e.Fun.(*ast.Ident); ok {
		if fn, ok := info.Uses[id].(*types.Func); ok {
			return b.userCall(e, fn, nil, want)
		}
	}
	if lit, ok := e.Fun.(*ast.FuncLit); ok {
		name, captured := b.closure(lit)
		args := captured
		for _, a := range e.Args {
			args = append(args, b.expr(a))
		}
		return b.emitCall(name, args, want, e)
	}
	return b.dynCall(e, want)
}

// receiver evaluates a method's receiver argument. When the method is
// promoted from an embedded struct, the receiver is that embedded field.
func (b *fb) receiver(sel *ast.SelectorExpr, fn *types.Func) Expr {
	_, ptrRecv := fn.Type().(*types.Signature).Recv().Type().(*types.Pointer)
	if index := b.l.info.Selections[sel].Index(); len(index) > 1 {
		l := b.fieldLoc(sel.X, index[:len(index)-1])
		// The type of the embedded field the method belongs to.
		cur := b.typeOf(sel.X)
		for _, i := range index[:len(index)-1] {
			st := cur.Underlying()
			if p, ok := st.(*types.Pointer); ok {
				st = p.Elem().Underlying()
			}
			cur = st.(*types.Struct).Field(i).Type()
		}
		p, fieldIsPtr := cur.Underlying().(*types.Pointer)
		switch {
		case fieldIsPtr && ptrRecv:
			return b.load(l, Ptr{})
		case fieldIsPtr:
			return b.load(b.deref(b.load(l, Ptr{})), b.zero(sel, p.Elem()))
		case ptrRecv:
			if l.Kind != LPtr {
				b.l.fail(sel, "taking the address of this expression")
			}
			if len(l.Path) == 0 {
				return l.Ptr
			}
			return PtrAdd{X: l.Ptr, Path: l.Path}
		}
		return b.load(l, b.zero(sel, cur))
	}
	_, isPtr := b.typeOf(sel.X).Underlying().(*types.Pointer)
	switch {
	case ptrRecv && isPtr, !ptrRecv && !isPtr:
		return b.expr(sel.X)
	case ptrRecv:
		return b.addr(sel.X)
	default:
		return b.load(b.deref(b.expr(sel.X)), b.zero(sel, b.typeOf(sel.X).Underlying().(*types.Pointer).Elem()))
	}
}

func (b *fb) userCall(e *ast.CallExpr, fn *types.Func, recv Expr, want int) []Expr {
	name := b.l.funcName(fn)
	fd, ok := b.l.decls[name]
	if !ok {
		b.l.fail(e, "the call to %s: that package is not one gotlaplus translates", name)
	}
	switch marker(fd) {
	case "not supported":
		b.l.fail(e, "the call to %s", name)
	case "intrinsic":
		return b.library(fn.Pkg().Path(), fn.Name(), e, want)
	case "in place":
		return b.inPlace(e, fn, want)
	case "generic":
		return b.genericTwin(e, fn, want)
	}
	name = b.instantiate(fn, e)
	b.l.need(name)
	var args []Expr
	if recv != nil {
		args = append(args, recv)
	}
	sig := fn.Type().(*types.Signature)
	if inst := b.l.instances[name]; inst != nil {
		// Use the parameter types of this copy, not the type parameters.
		sig = substType(fn.Origin().Type(), inst.env).(*types.Signature)
	}
	args = append(args, b.callArgs(e, sig)...)
	return b.emitCall(name, args, want, e)
}

// ruleAtomicLoad lets a rule read an atomic: x.Load() on a sync/atomic
// type, or atomic.LoadInt32(&x). In a rule these are plain reads.
func (b *fb) ruleAtomicLoad(e *ast.CallExpr) Expr {
	sel, ok := e.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	if s := b.l.info.Selections[sel]; s != nil && s.Kind() == types.MethodVal && sel.Sel.Name == "Load" {
		owner := methodOwner(s)
		if p, isPtr := owner.(*types.Pointer); isPtr {
			owner = p.Elem()
		}
		n, isNamed := owner.(*types.Named)
		if !isNamed || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "sync/atomic" {
			return nil
		}
		field := n.Underlying().(*types.Struct).Field(0).Name()
		base := b.base(sel.X)
		return Read{&Loc{Kind: base.Kind, Name: base.Name, Ptr: base.Ptr, Path: append(append([]PathElem(nil), base.Path...), PathElem{Field: field})}}
	}
	if pkg, name := pkgFunc(b.l.info, e); pkg == "sync/atomic" && strings.HasPrefix(name, "Load") && len(e.Args) == 1 {
		if u, isAddr := e.Args[0].(*ast.UnaryExpr); isAddr && u.Op == token.AND {
			return Read{b.loc(u.X)}
		}
	}
	return nil
}

// syncFuncValue is a method of a sync object used as a function value,
// such as wg.Done: a small function that calls it on the object.
func (b *fb) syncFuncValue(sel *ast.SelectorExpr) Expr {
	s := b.l.info.Selections[sel]
	switch sel.Sel.Name {
	case "Done", "Wait", "Lock", "Unlock", "RLock", "RUnlock", "Signal", "Broadcast":
	default:
		b.l.fail(sel, "the method value %s on a sync type", sel.Sel.Name)
	}
	outer := b.fn.Name
	if i := strings.Index(outer, "$"); i > 0 {
		outer = outer[:i]
	}
	b.l.lits[outer]++
	name := fmt.Sprintf("%s$%d", outer, b.l.lits[outer])
	b.l.prog.Funcs[name] = nil
	c := b.l.newFunc(name, b)
	c.env = b.env
	c.cur, c.src = b.cur, b.src
	arg := b.syncAddr(sel)
	if g, ok := arg.(Const); ok {
		if ref, isGlobal := g.V.(globalRef); isGlobal {
			c.syncCall(ref.loc, syncName(methodOwner(s)), sel.Sel.Name, nil)
			c.finish(nil)
			return MkRec{Keys: funcKeys, Vals: []Expr{Const{name}, MkSeq{}}}
		}
	}
	p := c.declare("p", Ptr{})
	c.fn.Params = []string{p}
	c.syncCall(&Loc{Kind: LPtr, Ptr: Local{p}}, syncName(methodOwner(s)), sel.Sel.Name, nil)
	c.finish(nil)
	return MkRec{Keys: funcKeys, Vals: []Expr{Const{name}, MkSeq{[]Expr{arg}}}}
}

// inPlace lowers a call such as sort.Ints(x). A slice is a value here, so
// the stand-in cannot change its argument; its inplaceX twin returns the
// new slice and the call becomes x = inplaceX(x, ...).
func (b *fb) inPlace(e *ast.CallExpr, fn *types.Func, want int) []Expr {
	helper, ok := fn.Pkg().Scope().Lookup("inplace" + fn.Name()).(*types.Func)
	if !ok {
		b.l.fail(e, "the call to %s", b.l.funcName(fn))
	}
	if !b.addressable(e.Args[0]) {
		b.l.fail(e.Args[0], "rearranging something that is not a variable with %s", b.l.funcName(fn))
	}
	target := b.loc(e.Args[0])
	name := b.instantiate(helper, e)
	b.l.need(name)
	sig := helper.Type().(*types.Signature)
	if inst := b.l.instances[name]; inst != nil {
		sig = substType(helper.Type(), inst.env).(*types.Signature)
	}
	out := b.temp(nilSlice())
	b.emit(&Instr{Op: OpCall, Fn: name, Args: b.callArgs(e, sig)})
	b.emit(&Instr{Op: OpResults, Rets: []string{out}})
	b.store(target, Local{out})
	return make([]Expr, want)
}

// genericTwin lowers a call such as sort.Slice(x, less), whose real
// version works on any slice through reflection. The stand-in has a generic
// twin, genericSlice[S ~[]E, E any], which is called with the static type
// of the first argument.
func (b *fb) genericTwin(e *ast.CallExpr, fn *types.Func, want int) []Expr {
	helper, ok := fn.Pkg().Scope().Lookup("generic" + fn.Name()).(*types.Func)
	st, isSl := b.typeOf(e.Args[0]).Underlying().(*types.Slice)
	if !ok || !isSl {
		b.l.fail(e, "the call to %s with an argument that is not a slice", b.l.funcName(fn))
	}
	params := helper.Type().(*types.Signature).TypeParams()
	env := map[*types.TypeParam]types.Type{params.At(0): b.typeOf(e.Args[0]), params.At(1): st.Elem()}
	name := b.l.funcName(helper) + "[" + b.l.tag(b.typeOf(e.Args[0])) + "]"
	b.l.instances[name] = &instance{decl: b.l.funcName(helper), env: env}
	b.l.need(name)
	sig := substType(helper.Type(), env).(*types.Signature)
	return b.emitCall(name, b.callArgs(e, sig), want, e)
}

// errorsAs lowers errors.As(err, &target): walk err and what it wraps
// until one of them is a value of target's type, and store it there.
func (b *fb) errorsAs(e *ast.CallExpr) Expr {
	ptr, ok := b.typeOf(e.Args[1]).Underlying().(*types.Pointer)
	if !ok {
		b.l.fail(e, "errors.As with a target that is not a pointer")
	}
	if _, have := b.l.decls["errors.Unwrap"]; !have {
		b.l.fail(e, "errors.As")
	}
	b.l.need("errors.Unwrap")
	cur := b.temp(nilIface())
	b.emit(&Instr{Op: OpAssign, Dst: cur, X: b.exprTo(e.Args[0], errorType)})
	target := b.temp(Ptr{})
	b.emit(&Instr{Op: OpAssign, Dst: target, X: b.expr(e.Args[1])})
	found := b.temp(false)
	head := b.here()
	more := b.emit(&Instr{Op: OpIf, X: Bin{"!=", Field{Local{cur}, "type"}, Const{""}}})
	match := b.emit(&Instr{Op: OpIf, X: b.typeTest(Local{cur}, ptr.Elem())})
	b.emit(&Instr{Op: OpStore, Loc: &Loc{Kind: LPtr, Ptr: Local{target}}, X: b.asserted(Local{cur}, ptr.Elem())})
	b.emit(&Instr{Op: OpAssign, Dst: found, X: Const{true}})
	done := b.emit(&Instr{Op: OpJump})
	b.fn.Instrs[match].Else = b.here()
	b.emit(&Instr{Op: OpCall, Fn: "errors.Unwrap", Args: []Expr{Local{cur}}})
	b.emit(&Instr{Op: OpResults, Rets: []string{cur}})
	j := b.emit(&Instr{Op: OpJump})
	b.fn.Instrs[j].Next = head
	b.fn.Instrs[more].Else = b.here()
	b.fn.Instrs[done].Next = b.here()
	return Local{found}
}

// pure copies an expression into a temporary when later instructions could
// change what it reads.
func (b *fb) pure(x Expr, at ast.Expr) Expr { return x }

func (b *fb) emitCall(name string, args []Expr, want int, at ast.Expr) []Expr {
	var rets []string
	var out []Expr
	if sig, ok := b.typeOf(at).(*types.Tuple); ok {
		for i := 0; i < sig.Len(); i++ {
			t := b.temp(b.zero(at, sig.At(i).Type()))
			rets = append(rets, t)
			out = append(out, Local{t})
		}
	} else if tv := b.l.info.Types[at]; tv.Type != nil && !tv.IsVoid() {
		t := b.temp(b.zero(at, tv.Type))
		rets = append(rets, t)
		out = append(out, Local{t})
	}
	b.emit(&Instr{Op: OpCall, Fn: name, Args: args})
	if len(rets) > 0 {
		b.emit(&Instr{Op: OpResults, Rets: rets})
	}
	for len(out) < want {
		out = append(out, nil)
	}
	return out
}

func (b *fb) builtin(name string, e *ast.CallExpr) []Expr {
	switch name {
	case "len":
		if _, isChan := b.typeOf(e.Args[0]).Underlying().(*types.Chan); isChan {
			dst := b.temp(0)
			b.emit(&Instr{Op: OpChanLen, Dst: dst, X: b.expr(e.Args[0]), Fn: "len"})
			return []Expr{Local{dst}}
		}
		if _, isMap := b.typeOf(e.Args[0]).Underlying().(*types.Map); isMap {
			return []Expr{b.load(&Loc{Kind: LPtr, Ptr: b.expr(e.Args[0]), Map: true, Path: []PathElem{{Pseudo: "len"}}}, 0)}
		}
		if isSlice(b.typeOf(e.Args[0])) {
			return []Expr{Field{b.expr(e.Args[0]), "len"}}
		}
		return []Expr{Len{b.expr(e.Args[0])}}
	case "cap":
		if _, isChan := b.typeOf(e.Args[0]).Underlying().(*types.Chan); isChan {
			dst := b.temp(0)
			b.emit(&Instr{Op: OpChanLen, Dst: dst, X: b.expr(e.Args[0]), Fn: "cap"})
			return []Expr{Local{dst}}
		}
		if !isSlice(b.typeOf(e.Args[0])) {
			b.l.fail(e, "cap of a %s", b.typeOf(e.Args[0]))
		}
		return []Expr{Field{b.expr(e.Args[0]), "cap"}}
	case "append":
		return []Expr{b.appendCall(e)}
	case "copy":
		return []Expr{b.copyCall(e)}
	case "make":
		t := b.typeOf(e)
		switch u := t.Underlying().(type) {
		case *types.Chan:
			var capacity Expr = Const{0}
			if len(e.Args) > 1 {
				capacity = b.expr(e.Args[1])
			}
			dst := b.temp(Chan{})
			b.checks = append(b.checks, Guard{Cond: Bin{">=", capacity, Const{0}}, Msg: "makechan: size out of range"})
			b.emit(&Instr{Op: OpMakeChan, Dst: dst, X: capacity})
			return []Expr{Local{dst}}
		case *types.Slice:
			n := b.expr(e.Args[1])
			c := n
			if len(e.Args) > 2 {
				c = b.expr(e.Args[2])
			}
			b.checks = append(b.checks, Guard{Cond: Bin{"&&", Bin{">=", n, Const{0}}, Bin{"<=", n, c}}, Msg: "makeslice: len out of range"})
			return []Expr{b.newSlice(Repeat{N: c, V: Const{b.zero(e, u.Elem())}}, n, c)}
		case *types.Map:
			b.zero(e, t)
			dst := b.temp(Ptr{})
			b.emit(&Instr{Op: OpNew, Dst: dst, X: MkMap{}})
			return []Expr{Local{dst}}
		}
		b.l.fail(e, "make(%s)", types.TypeString(t, types.RelativeTo(b.l.pkg)))
	case "new":
		dst := b.temp(Ptr{})
		b.emit(&Instr{Op: OpNew, Dst: dst, X: Const{b.zero(e, b.typeOf(e.Args[0]))}})
		return []Expr{Local{dst}}
	case "panic":
		msg := b.message(e.Args[0])
		if t := b.typeOf(e.Args[0]); !types.IsInterface(t) {
			msg = MkRec{Keys: ifaceKeys, Vals: []Expr{Const{b.l.tag(t)}, msg}}
		}
		b.emit(&Instr{Op: OpPanic, X: msg})
		return []Expr{nil}
	case "recover":
		dst := b.temp(nilIface())
		b.fn.Recovers = true
		b.emit(&Instr{Op: OpRecover, Dst: dst})
		return []Expr{Local{dst}}
	case "close":
		b.emit(&Instr{Op: OpClose, X: b.expr(e.Args[0])})
		return []Expr{nil}
	case "delete":
		u := b.typeOf(e.Args[0]).Underlying().(*types.Map)
		m := b.expr(e.Args[0])
		b.emit(&Instr{Op: OpDelete, Loc: &Loc{Kind: LPtr, Ptr: m, Map: true, Path: []PathElem{{Key: b.exprTo(e.Args[1], u.Key()), Zero: b.zero(e, u.Elem())}}}})
		return []Expr{nil}
	case "print", "println":
		return []Expr{nil}
	}
	b.l.fail(e, "the builtin %s", name)
	return nil
}

// message is the argument of a panic: a string, or fmt.Sprintf and friends.
func (b *fb) message(e ast.Expr) Expr {
	if call, ok := e.(*ast.CallExpr); ok {
		if pkg, name := pkgFunc(b.l.info, call); pkg == "fmt" && name == "Sprintf" {
			// With a recover in the program the message can be inspected,
			// so it has to be exact.
			return b.sprintf(call.Args[0], call.Args[1:], !b.l.hasRecover)
		}
	}
	return b.expr(e)
}

func (b *fb) library(pkg, name string, e *ast.CallExpr, want int) []Expr {
	switch pkg + "." + name {
	case "fmt.Println", "fmt.Printf", "fmt.Print", "log.Println", "log.Printf", "log.Print", "time.Sleep", "runtime.Gosched":
		return make([]Expr, want) // no effect on the model
	case "time.After", "time.newTimerChan", "time.newTickerChan":
		// A channel that a receive can succeed on at any moment.
		dst := b.temp(Chan{})
		mode := "timer"
		if name == "newTickerChan" {
			mode = "ticker"
		}
		b.emit(&Instr{Op: OpMakeChan, Dst: dst, X: Const{1}, Fn: mode})
		return []Expr{Local{dst}}
	case "time.disarm", "time.arm":
		dst := b.temp(false)
		mode := ""
		if name == "arm" {
			mode = "timer"
		}
		b.emit(&Instr{Op: OpArm, Dst: dst, X: b.expr(e.Args[0]), Fn: mode})
		return []Expr{Local{dst}}
	case "math/rand.Intn", "math/rand/v2.IntN":
		dst := b.temp(0)
		n := b.expr(e.Args[0])
		b.checks = append(b.checks, Guard{Cond: Bin{">", n, Const{0}}, Msg: "invalid argument to Intn"})
		b.emit(&Instr{Op: OpChoose, Dst: dst, X: n})
		return []Expr{Local{dst}}
	case "fmt.Errorf":
		return []Expr{b.errorf(e)}
	case "errors.As":
		return []Expr{b.errorsAs(e)}
	case "time.Now", "time.Since", "time.Until":
		b.l.fail(e, "the call to %s.%s: the real clock is outside what TLC can check", pkg, name)
	case "fmt.Sprintf":
		return []Expr{b.sprintf(e.Args[0], e.Args[1:], false)}
	case "strconv.Itoa":
		return []Expr{Sprintf{Format: "%d", Args: []Expr{b.expr(e.Args[0])}, Kinds: []byte{'i'}}}
	case "sync.NewCond":
		arg := b.typeOf(e.Args[0])
		if !types.IsInterface(arg) && b.l.tag(arg) != "*sync.Mutex" && b.l.tag(arg) != "*sync.RWMutex" {
			b.l.fail(e, "sync.NewCond with a Locker of type %s (a *sync.Mutex, a *sync.RWMutex or an RLocker is understood)", b.l.tag(arg))
		}
		locker := b.exprTo(e.Args[0], b.l.info.Uses[e.Fun.(*ast.SelectorExpr).Sel].Type().(*types.Signature).Params().At(0).Type())
		dst := b.temp(Ptr{})
		b.emit(&Instr{Op: OpNew, Dst: dst, X: MkRec{Keys: []string{"L", "waiters"}, Vals: []Expr{locker, Const{Seq{}}}}})
		return []Expr{Local{dst}}
	}
	b.l.fail(e, "the call to %s.%s", pkg, name)
	return nil
}

// syncCall lowers a method call on a sync type at location l.
func (b *fb) syncCall(l *Loc, typ, method string, e *ast.CallExpr) {
	op := func(o Op, x Expr) { b.emit(&Instr{Op: o, Loc: l, X: x, RW: typ == "RWMutex"}) }
	switch typ + "." + method {
	case "Mutex.Lock":
		op(OpLock, nil)
	case "Mutex.Unlock":
		op(OpUnlock, nil)
	case "RWMutex.Lock":
		op(OpWLockWant, nil)
		op(OpLock, nil)
	case "RWMutex.Unlock":
		op(OpUnlock, nil)
	case "RWMutex.RLock":
		op(OpRLock, nil)
	case "RWMutex.RUnlock":
		op(OpRUnlock, nil)
	case "WaitGroup.Add":
		op(OpWgAdd, b.expr(e.Args[0]))
	case "WaitGroup.Done":
		op(OpWgAdd, Const{-1})
	case "WaitGroup.Wait":
		op(OpWgWait, nil)
	case "Cond.Wait":
		op(OpCondWait1, nil)
		op(OpCondWait2, nil)
	case "Cond.Signal":
		op(OpSignal, nil)
	case "Cond.Broadcast":
		op(OpBroadcast, nil)
	case "Once.Do":
		ran := b.temp(false)
		b.emit(&Instr{Op: OpOnceEnter, Loc: l, Dst: ran})
		br := b.emit(&Instr{Op: OpIf, X: Local{ran}})
		lit, ok := e.Args[0].(*ast.FuncLit)
		if ok {
			name, captured := b.closure(lit)
			b.emit(&Instr{Op: OpCall, Fn: name, Args: captured})
		} else if id, isID := e.Args[0].(*ast.Ident); isID {
			fn, isFn := b.l.info.Uses[id].(*types.Func)
			if isFn {
				b.l.need(b.l.funcName(fn))
				b.emit(&Instr{Op: OpCall, Fn: b.l.funcName(fn)})
			} else {
				b.emit(&Instr{Op: OpCall, X: b.expr(e.Args[0])})
			}
		} else {
			b.emit(&Instr{Op: OpCall, X: b.expr(e.Args[0])})
		}
		b.emit(&Instr{Op: OpOnceLeave, Loc: l})
		b.fn.Instrs[br].Else = b.here()
	default:
		b.l.fail(e, "sync.%s.%s", typ, method)
	}
}

// closure lifts a function literal into a function of its own. The
// variables it captures become leading parameters holding pointers to
// their heap cells.
func (b *fb) closure(lit *ast.FuncLit) (name string, captured []Expr) {
	outer := b.fn.Name
	if i := strings.Index(outer, "$"); i > 0 {
		outer = outer[:i]
	}
	b.l.lits[outer]++
	name = fmt.Sprintf("%s$%d", outer, b.l.lits[outer])
	b.l.prog.Funcs[name] = nil
	c := b.l.newFunc(name, b)
	c.env = b.env
	seen := map[types.Object]bool{}
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, ok := b.l.info.Uses[id].(*types.Var)
		if !ok || v.IsField() || isGlobal(v) || seen[v] {
			return true
		}
		if v.Pos() >= lit.Pos() && v.Pos() <= lit.End() {
			return true
		}
		seen[v] = true
		outerName, ok := b.names[v]
		if !ok {
			b.l.fail(id, "the captured variable %s", v.Name())
		}
		p := c.declare(v.Name(), Ptr{})
		c.names[v] = p
		c.fn.Params = append(c.fn.Params, p)
		captured = append(captured, Local{outerName})
		return true
	})
	c.cur, c.src = b.cur, b.src
	c.sig, _ = b.typeOf(lit).(*types.Signature)
	c.signature(lit.Type)
	c.block(lit.Body)
	c.finish(lit.Body)
	return name, captured
}

// spawn lowers the call of a go or defer statement.
func (b *fb) spawn(op Op, call *ast.CallExpr) {
	info := b.l.info
	if lit, ok := call.Fun.(*ast.FuncLit); ok {
		name, args := b.closure(lit)
		for _, a := range call.Args {
			args = append(args, b.expr(a))
		}
		b.emit(&Instr{Op: op, Fn: name, Args: args})
		return
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		if s := info.Selections[sel]; s != nil && s.Kind() == types.MethodVal {
			if owner := methodOwner(s); isSyncType(owner) {
				b.thunk(op, call, func(c *fb, p Expr) {
					c.syncCall(&Loc{Kind: LPtr, Ptr: p}, syncName(owner), sel.Sel.Name, call)
				}, b.syncAddr(sel))
				return
			}
			if types.IsInterface(s.Recv()) {
				b.l.fail(call, "a method called through an interface directly in a go or defer statement (wrap it in func() { ... }())")
			}
			fn := s.Obj().(*types.Func)
			args := append([]Expr{b.receiver(sel, fn)}, b.callArgs(call, fn.Type().(*types.Signature))...)
			name := b.l.funcName(fn)
			if _, have := b.l.decls[name]; !have {
				b.l.fail(call, "the call to %s", name)
			}
			b.l.need(name)
			b.emit(&Instr{Op: op, Fn: name, Args: args})
			return
		}
	}
	if id, ok := call.Fun.(*ast.Ident); ok {
		if fn, ok := info.Uses[id].(*types.Func); ok {
			args := b.callArgs(call, fn.Type().(*types.Signature))
			name := b.l.funcName(fn)
			if _, have := b.l.decls[name]; !have {
				b.l.fail(call, "the call to %s", name)
			}
			b.l.need(name)
			b.emit(&Instr{Op: op, Fn: name, Args: args})
			return
		}
		if _, builtin := info.Uses[id].(*types.Builtin); builtin && id.Name == "close" {
			b.thunk(op, call, func(c *fb, p Expr) { c.emit(&Instr{Op: OpClose, X: p}) }, b.expr(call.Args[0]))
			return
		}
	}
	sig, isFunc := b.typeOf(call.Fun).Underlying().(*types.Signature)
	if !isFunc {
		b.l.fail(call, "this call in a go or defer statement")
	}
	fv := b.expr(call.Fun)
	b.emit(&Instr{Op: op, X: fv, Args: b.callArgs(call, sig)})
}

// syncAddr is a pointer to a sync object. A package-level one that has no
// heap cell is addressed by a pointer to the global itself.
func (b *fb) syncAddr(sel *ast.SelectorExpr) Expr {
	x := sel.X
	if _, isPtr := b.typeOf(x).Underlying().(*types.Pointer); isPtr && len(b.l.info.Selections[sel].Index()) == 1 {
		return b.expr(x)
	}
	l := b.syncLoc(sel)
	if l.Kind == LGlobal {
		return Const{globalRef{l}}
	}
	if l.Kind != LPtr {
		b.l.fail(sel, "taking the address of this expression")
	}
	if len(l.Path) == 0 {
		return l.Ptr
	}
	return PtrAdd{X: l.Ptr, Path: l.Path}
}

// globalRef stands for a package-level location inside a thunk.
type globalRef struct{ loc *Loc }

// thunk makes a one-instruction function for a deferred or spawned builtin
// operation and emits the go or defer of it.
func (b *fb) thunk(op Op, call *ast.CallExpr, body func(c *fb, p Expr), arg Expr) {
	outer := b.fn.Name
	if i := strings.Index(outer, "$"); i > 0 {
		outer = outer[:i]
	}
	b.l.lits[outer]++
	name := fmt.Sprintf("%s$%d", outer, b.l.lits[outer])
	b.l.prog.Funcs[name] = nil
	c := b.l.newFunc(name, b)
	c.env = b.env
	c.cur, c.src = b.cur, strings.TrimPrefix(strings.TrimPrefix(b.src, "defer "), "go ")
	var args []Expr
	if g, ok := arg.(Const); ok {
		if ref, isGlobal := g.V.(globalRef); isGlobal {
			// Operate on the global directly.
			sel := call.Fun.(*ast.SelectorExpr)
			s := b.l.info.Selections[sel]
			c.syncCall(ref.loc, syncName(methodOwner(s)), sel.Sel.Name, call)
			c.finish(nil)
			b.emit(&Instr{Op: op, Fn: name})
			return
		}
	}
	p := c.declare("p", arg0Zero(arg))
	c.fn.Params = []string{p}
	args = []Expr{arg}
	body(c, Local{p})
	c.finish(nil)
	b.emit(&Instr{Op: op, Fn: name, Args: args})
}

func arg0Zero(Expr) Value { return Ptr{} }

// ---- statements ----

func (b *fb) block(s *ast.BlockStmt) {
	for _, st := range s.List {
		b.stmt(st)
	}
}

func (b *fb) stmt(s ast.Stmt) {
	b.pos(s)
	switch s := s.(type) {
	case *ast.BlockStmt:
		b.block(s)
	case *ast.EmptyStmt:
	case *ast.ExprStmt:
		switch x := s.X.(type) {
		case *ast.CallExpr:
			b.call(x, 0)
		case *ast.UnaryExpr:
			if x.Op != token.ARROW {
				b.l.fail(s, "this statement")
			}
			b.recv(x.X, "", "")
		default:
			b.l.fail(s, "this statement")
		}
	case *ast.DeclStmt:
		gd := s.Decl.(*ast.GenDecl)
		if gd.Tok != token.VAR {
			if gd.Tok == token.CONST || gd.Tok == token.TYPE {
				return
			}
			b.l.fail(s, "this declaration")
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			if len(vs.Values) > 0 && len(vs.Values) != len(vs.Names) {
				b.l.fail(vs, "a multi-value declaration")
			}
			for i, id := range vs.Names {
				if id.Name == "_" {
					continue
				}
				var v Expr = Const{b.zero(id, b.l.info.Defs[id].Type())}
				if len(vs.Values) > 0 {
					v = b.exprTo(vs.Values[i], b.l.info.Defs[id].Type())
				}
				b.define(id, v)
			}
		}
	case *ast.AssignStmt:
		b.assign(s)
	case *ast.IncDecStmt:
		l := b.loc(s.X)
		op := "+"
		if s.Tok == token.DEC {
			op = "-"
		}
		var one Expr = Const{1}
		if isFloat(b.typeOf(s.X)) {
			one = Const{ratValue(1, 1)}
		}
		b.store(l, b.arith(op, b.load(l, 0), one, b.typeOf(s.X), s))
	case *ast.SendStmt:
		ch, v := b.expr(s.Chan), b.exprTo(s.Value, b.typeOf(s.Chan).Underlying().(*types.Chan).Elem())
		i := b.emit(&Instr{Op: OpSelect, Else: -1})
		b.fn.Instrs[i].Cases = []SelCase{{Send: true, Ch: ch, Val: v, Next: i + 1}}
	case *ast.GoStmt:
		b.spawn(OpGo, s.Call)
	case *ast.DeferStmt:
		b.spawn(OpDefer, s.Call)
	case *ast.ReturnStmt:
		var args []Expr
		if len(s.Results) == 1 && b.fn.Results > 1 {
			args = b.call(s.Results[0].(*ast.CallExpr), b.fn.Results)
		} else {
			for i, r := range s.Results {
				var to types.Type
				if b.sig != nil && i < b.sig.Results().Len() {
					to = b.sig.Results().At(i).Type()
				}
				if to == nil {
					to = b.typeOf(r)
				}
				args = append(args, b.exprTo(r, to))
			}
		}
		if len(b.named) > 0 {
			// return x, y assigns the named results; they are read again
			// after the deferred calls.
			var vals []Expr
			for i, a := range args {
				t := b.temp(b.zero(s, b.named[i].Type()))
				b.emit(&Instr{Op: OpAssign, Dst: t, X: a})
				vals = append(vals, Local{t})
			}
			for i, v := range vals {
				b.store(b.varLoc(b.named[i], s), v)
			}
			args = nil
		}
		b.emit(&Instr{Op: OpRet, Args: args})
	case *ast.IfStmt:
		if s.Init != nil {
			b.stmt(s.Init)
			b.pos(s)
		}
		br := b.emit(&Instr{Op: OpIf, X: b.expr(s.Cond)})
		b.block(s.Body)
		if s.Else == nil {
			b.fn.Instrs[br].Else = b.here()
			return
		}
		skip := b.emit(&Instr{Op: OpJump})
		b.fn.Instrs[br].Else = b.here()
		b.stmt(s.Else)
		b.fn.Instrs[skip].Next = b.here()
	case *ast.ForStmt:
		b.forStmt(s, "")
	case *ast.RangeStmt:
		b.rangeStmt(s, "")
	case *ast.SwitchStmt:
		b.switchStmt(s)
	case *ast.TypeSwitchStmt:
		b.typeSwitch(s)
	case *ast.SelectStmt:
		b.selectStmt(s)
	case *ast.LabeledStmt:
		if b.labels == nil {
			b.labels = map[string]int{}
		}
		b.labels[s.Label.Name] = b.here()
		switch inner := s.Stmt.(type) {
		case *ast.ForStmt:
			b.forStmt(inner, s.Label.Name)
		case *ast.RangeStmt:
			b.rangeStmt(inner, s.Label.Name)
		default:
			if b.labels == nil {
				b.labels = map[string]int{}
			}
			b.labels[s.Label.Name] = b.here()
			b.stmt(s.Stmt)
			return
		}
	case *ast.BranchStmt:
		b.branch(s)
	default:
		b.l.fail(s, "this statement")
	}
}

func (b *fb) branch(s *ast.BranchStmt) {
	if s.Tok == token.GOTO {
		b.gotos = append(b.gotos, pendingGoto{b.emit(&Instr{Op: OpJump}), s.Label.Name, s})
		return
	}
	if s.Tok != token.BREAK && s.Tok != token.CONTINUE {
		b.l.fail(s, "%s here", s.Tok)
	}
	for i := len(b.loops) - 1; i >= 0; i-- {
		lp := b.loops[i]
		if s.Label != nil && lp.label != s.Label.Name {
			continue
		}
		if s.Tok == token.CONTINUE && lp.isSwitch {
			continue
		}
		j := b.emit(&Instr{Op: OpJump})
		if s.Tok == token.BREAK {
			lp.brk = append(lp.brk, j)
		} else {
			lp.cont = append(lp.cont, j)
		}
		return
	}
	b.l.fail(s, "this %s", s.Tok)
}

func (b *fb) patch(list []int, target int) {
	for _, j := range list {
		b.fn.Instrs[j].Next = target
	}
}

func (b *fb) assign(s *ast.AssignStmt) {
	define := s.Tok == token.DEFINE
	set := func(lhs ast.Expr, v Expr) {
		id, isID := lhs.(*ast.Ident)
		if isID && id.Name == "_" {
			return
		}
		if define && isID && b.l.info.Defs[id] != nil {
			b.define(id, v)
			return
		}
		b.store(b.loc(lhs), v)
	}
	if s.Tok != token.ASSIGN && s.Tok != token.DEFINE {
		// x op= y
		ops := map[token.Token]string{token.ADD_ASSIGN: "+", token.SUB_ASSIGN: "-", token.MUL_ASSIGN: "*", token.QUO_ASSIGN: "/", token.REM_ASSIGN: "%"}
		op, ok := ops[s.Tok]
		if !ok {
			b.l.fail(s, "the operator %s", s.Tok)
		}
		l := b.loc(s.Lhs[0])
		cur := b.load(l, 0)
		y := b.expr(s.Rhs[0])
		out := b.arith(op, cur, y, b.typeOf(s.Lhs[0]), s)
		if out == nil {
			b.l.fail(s, "the operator %s", s.Tok)
		}
		b.store(l, out)
		return
	}
	if len(s.Lhs) == 2 && len(s.Rhs) == 1 {
		if u, ok := s.Rhs[0].(*ast.UnaryExpr); ok && u.Op == token.ARROW {
			v := b.temp(b.zero(u, b.typeOf(u.X).Underlying().(*types.Chan).Elem()))
			okv := b.temp(false)
			b.recv(u.X, v, okv)
			set(s.Lhs[0], Local{v})
			set(s.Lhs[1], Local{okv})
			return
		}
	}
	if len(s.Lhs) == 2 && len(s.Rhs) == 1 {
		if ix, ok := s.Rhs[0].(*ast.IndexExpr); ok {
			if u, isMap := b.typeOf(ix.X).Underlying().(*types.Map); isMap {
				v, okv := b.temp(b.zero(ix, u.Elem())), b.temp(false)
				b.emit(&Instr{Op: OpLoad, Dst: v, Ok: okv, Loc: b.loc(ix)})
				set(s.Lhs[0], Local{v})
				set(s.Lhs[1], Local{okv})
				return
			}
		}
	}
	lhsType := func(lhs ast.Expr) types.Type {
		if id, isID := lhs.(*ast.Ident); isID {
			if id.Name == "_" {
				return nil
			}
			if obj := b.l.info.Defs[id]; obj != nil {
				return obj.Type()
			}
		}
		return b.typeOf(lhs)
	}
	if len(s.Lhs) == 2 && len(s.Rhs) == 1 {
		if ta, ok := s.Rhs[0].(*ast.TypeAssertExpr); ok {
			v, okv := b.assertOk(ta)
			tv, tok := b.temp(b.zero(ta, b.typeOf(ta.Type))), b.temp(false)
			b.emit(&Instr{Op: OpAssign, Dst: tv, X: v})
			b.emit(&Instr{Op: OpAssign, Dst: tok, X: okv})
			set(s.Lhs[0], Local{tv})
			set(s.Lhs[1], Local{tok})
			return
		}
	}
	if len(s.Lhs) > 1 && len(s.Rhs) == 1 {
		call, ok := s.Rhs[0].(*ast.CallExpr)
		if !ok {
			b.l.fail(s, "this multi-value assignment")
		}
		results, _ := b.typeOf(call).(*types.Tuple)
		for i, r := range b.call(call, len(s.Lhs)) {
			if results != nil && i < results.Len() {
				r = b.conv(r, results.At(i).Type(), lhsType(s.Lhs[i]))
			}
			set(s.Lhs[i], r)
		}
		return
	}
	if len(s.Lhs) == 1 {
		if id, isID := s.Lhs[0].(*ast.Ident); isID && id.Name == "_" {
			if !b.isNil(s.Rhs[0]) {
				b.expr(s.Rhs[0])
			}
			return
		}
		set(s.Lhs[0], b.exprTo(s.Rhs[0], lhsType(s.Lhs[0])))
		return
	}
	// a, b = b, a: evaluate everything, then assign.
	var vals []Expr
	for i, r := range s.Rhs {
		to := lhsType(s.Lhs[i])
		if to == nil {
			to = b.typeOf(r)
		}
		t := b.temp(b.zero(r, to))
		b.emit(&Instr{Op: OpAssign, Dst: t, X: b.exprTo(r, to)})
		vals = append(vals, Local{t})
	}
	for i, lhs := range s.Lhs {
		set(lhs, vals[i])
	}
}

func (b *fb) forStmt(s *ast.ForStmt, label string) {
	// A loop variable a closure captures gets a fresh heap cell on every
	// iteration, as Go 1.22 specifies.
	var perIter []*ast.Ident
	if init, ok := s.Init.(*ast.AssignStmt); ok && init.Tok == token.DEFINE {
		for _, lhs := range init.Lhs {
			if id, ok := lhs.(*ast.Ident); ok && b.l.escaped[b.l.info.Defs[id]] {
				perIter = append(perIter, id)
			}
		}
	}
	if s.Init != nil {
		b.stmt(s.Init)
	}
	b.pos(s)
	head := b.here()
	lp := &loop{label: label}
	b.loops = append(b.loops, lp)
	br := -1
	if s.Cond != nil {
		br = b.emit(&Instr{Op: OpIf, X: b.expr(s.Cond)})
	}
	b.block(s.Body)
	b.pos(s)
	b.patch(lp.cont, b.here())
	for _, id := range perIter {
		obj := b.l.info.Defs[id]
		name := b.names[obj]
		t := b.temp(b.zero(id, obj.Type()))
		b.emit(&Instr{Op: OpLoad, Dst: t, Loc: &Loc{Kind: LPtr, Ptr: Local{name}}})
		b.emit(&Instr{Op: OpNew, Dst: name, X: Local{t}})
	}
	if s.Post != nil {
		b.stmt(s.Post)
		b.pos(s)
	}
	j := b.emit(&Instr{Op: OpJump})
	b.fn.Instrs[j].Next = head
	if br >= 0 {
		b.fn.Instrs[br].Else = b.here()
	}
	b.patch(lp.brk, b.here())
	b.loops = b.loops[:len(b.loops)-1]
}

func (b *fb) rangeStmt(s *ast.RangeStmt, label string) {
	t := b.typeOf(s.X).Underlying()
	lp := &loop{label: label}
	setVar := func(e ast.Expr, v Expr) {
		if e == nil {
			return
		}
		id, ok := e.(*ast.Ident)
		if ok && id.Name == "_" {
			return
		}
		if s.Tok == token.DEFINE && ok {
			if name, declared := b.names[b.l.info.Defs[id]]; declared {
				if b.l.escaped[b.l.info.Defs[id]] {
					b.emit(&Instr{Op: OpNew, Dst: name, X: v})
				} else {
					b.emit(&Instr{Op: OpAssign, Dst: name, X: v})
				}
				return
			}
			b.define(id, v)
			return
		}
		b.store(b.loc(e), v)
	}
	if _, isChan := t.(*types.Chan); isChan {
		ch := b.temp(Chan{})
		b.emit(&Instr{Op: OpAssign, Dst: ch, X: b.expr(s.X)})
		v := b.temp(b.zero(s, t.(*types.Chan).Elem()))
		ok := b.temp(false)
		head := b.here()
		i := b.emit(&Instr{Op: OpSelect, Else: -1})
		b.fn.Instrs[i].Cases = []SelCase{{Ch: Local{ch}, Dst: v, Ok: ok, Next: i + 1, Zero: b.zero(s, t.(*types.Chan).Elem())}}
		br := b.emit(&Instr{Op: OpIf, X: Local{ok}})
		setVar(s.Key, Local{v})
		b.loops = append(b.loops, lp)
		b.block(s.Body)
		b.pos(s)
		b.patch(lp.cont, b.here())
		j := b.emit(&Instr{Op: OpJump})
		b.fn.Instrs[j].Next = head
		b.fn.Instrs[br].Else = b.here()
		b.patch(lp.brk, b.here())
		b.loops = b.loops[:len(b.loops)-1]
		return
	}
	if u, isMap := t.(*types.Map); isMap {
		// Go visits map entries in no fixed order, so every order is tried.
		// The keys are those present when the loop starts; one that is
		// deleted before its turn is skipped.
		m := b.temp(Ptr{})
		b.emit(&Instr{Op: OpAssign, Dst: m, X: b.expr(s.X)})
		rem := b.temp(SetVal{})
		b.emit(&Instr{Op: OpLoad, Dst: rem, Loc: &Loc{Kind: LPtr, Ptr: Local{m}, Map: true, Path: []PathElem{{Pseudo: "keys"}}}})
		k := b.temp(b.zero(s, u.Key()))
		v, present := b.temp(b.zero(s, u.Elem())), b.temp(false)
		head := b.here()
		br := b.emit(&Instr{Op: OpIf, X: Un{"!", SetEmpty{Local{rem}}}})
		b.emit(&Instr{Op: OpChooseFrom, Dst: k, X: Local{rem}})
		b.emit(&Instr{Op: OpAssign, Dst: rem, X: SetWithout{Local{rem}, Local{k}}})
		b.emit(&Instr{Op: OpLoad, Dst: v, Ok: present, Loc: &Loc{Kind: LPtr, Ptr: Local{m}, Map: true, Path: []PathElem{{Key: Local{k}, Zero: b.zero(s, u.Elem())}}}})
		skip := b.emit(&Instr{Op: OpIf, X: Local{present}})
		setVar(s.Key, Local{k})
		setVar(s.Value, Local{v})
		b.loops = append(b.loops, lp)
		b.block(s.Body)
		b.pos(s)
		b.patch(lp.cont, b.here())
		j := b.emit(&Instr{Op: OpJump})
		b.fn.Instrs[j].Next = head
		b.fn.Instrs[skip].Else = head
		b.fn.Instrs[br].Else = b.here()
		b.patch(lp.brk, b.here())
		b.loops = b.loops[:len(b.loops)-1]
		return
	}
	// Over an integer, the elements of a slice, or a copy of an array or
	// string.
	var n Expr
	var seq string
	var view Expr
	if basic, isInt := t.(*types.Basic); isInt && basic.Info()&types.IsInteger != 0 {
		limit := b.temp(0)
		b.emit(&Instr{Op: OpAssign, Dst: limit, X: b.expr(s.X)})
		n = Local{limit}
	} else {
		switch u := t.(type) {
		case *types.Slice:
			// The slice is evaluated once; its elements are read as the
			// loop reaches them.
			view = b.held(b.expr(s.X))
			n = Field{view, "len"}
		case *types.Array:
		case *types.Basic:
			if u.Info()&types.IsString == 0 {
				b.l.fail(s, "range over a %s", b.typeOf(s.X))
			}
			b.l.note("range over a string visits its bytes, which is the same as Go for ASCII text")
		default:
			b.l.fail(s, "range over a %s", b.typeOf(s.X))
		}
		if view == nil {
			seq = b.temp(Seq{})
			b.emit(&Instr{Op: OpAssign, Dst: seq, X: b.expr(s.X)})
			n = Len{Local{seq}}
		}
	}
	i := b.temp(0)
	b.emit(&Instr{Op: OpAssign, Dst: i, X: Const{0}})
	head := b.here()
	br := b.emit(&Instr{Op: OpIf, X: Bin{"<", Local{i}, n}})
	setVar(s.Key, Local{i})
	if id, isID := s.Value.(*ast.Ident); s.Value != nil && !(isID && id.Name == "_") {
		switch {
		case view != nil:
			elem := t.(*types.Slice).Elem()
			loc := &Loc{Kind: LPtr, Ptr: Field{view, "arr"}, Path: []PathElem{{Index: Bin{"+", Field{view, "off"}, Local{i}}, Raw: true}}}
			setVar(s.Value, b.load(loc, b.zero(s, elem)))
		case seq != "":
			setVar(s.Value, Index{Local{seq}, Local{i}})
		}
	}
	b.loops = append(b.loops, lp)
	b.block(s.Body)
	b.pos(s)
	b.patch(lp.cont, b.here())
	b.emit(&Instr{Op: OpAssign, Dst: i, X: Bin{"+", Local{i}, Const{1}}})
	j := b.emit(&Instr{Op: OpJump})
	b.fn.Instrs[j].Next = head
	b.fn.Instrs[br].Else = b.here()
	b.patch(lp.brk, b.here())
	b.loops = b.loops[:len(b.loops)-1]
}

func (b *fb) switchStmt(s *ast.SwitchStmt) {
	if s.Init != nil {
		b.stmt(s.Init)
		b.pos(s)
	}
	var tag Expr
	if s.Tag != nil {
		t := b.temp(b.zeroOf(s.Tag))
		b.emit(&Instr{Op: OpAssign, Dst: t, X: b.expr(s.Tag)})
		tag = Local{t}
	}
	lp := &loop{isSwitch: true}
	b.loops = append(b.loops, lp)
	// Conditions are tested in order; the bodies follow, so that a
	// fallthrough can jump from one body into the next.
	var ends []int
	var tests []int // per clause, the branch taken when its condition holds
	clauses := s.Body.List
	deflt := -1
	for i, c := range clauses {
		cc := c.(*ast.CaseClause)
		if cc.List == nil {
			deflt = i
			tests = append(tests, -1)
			continue
		}
		b.pos(cc)
		var cond Expr
		for _, e := range cc.List {
			var one Expr = b.expr(e)
			if tag != nil {
				one = Bin{"==", tag, b.conv(one, b.typeOf(e), b.typeOf(s.Tag))}
			}
			if cond == nil {
				cond = one
			} else {
				cond = Bin{"||", cond, one}
			}
		}
		// Taken: jump to the body (patched below). Not taken: next test.
		br := b.emit(&Instr{Op: OpIf, X: Un{"!", cond}})
		tests = append(tests, b.emit(&Instr{Op: OpJump}))
		b.fn.Instrs[br].Next = b.here()
		b.fn.Instrs[br].Else = tests[len(tests)-1]
	}
	none := b.emit(&Instr{Op: OpJump}) // no case matched
	starts := make([]int, len(clauses))
	var falls []int // jumps into the following body
	for i, c := range clauses {
		cc := c.(*ast.CaseClause)
		starts[i] = b.here()
		for _, j := range falls {
			b.fn.Instrs[j].Next = starts[i]
		}
		falls = nil
		b.pos(cc)
		fell := false
		for _, st := range cc.Body {
			if bs, ok := st.(*ast.BranchStmt); ok && bs.Tok == token.FALLTHROUGH {
				falls = append(falls, b.emit(&Instr{Op: OpJump}))
				fell = true
				continue
			}
			b.stmt(st)
		}
		if !fell {
			ends = append(ends, b.emit(&Instr{Op: OpJump}))
		}
	}
	for i, t := range tests {
		if t >= 0 {
			b.fn.Instrs[t].Next = starts[i]
		}
	}
	if deflt >= 0 {
		b.fn.Instrs[none].Next = starts[deflt]
	} else {
		b.fn.Instrs[none].Next = b.here()
	}
	b.patch(ends, b.here())
	b.patch(lp.brk, b.here())
	b.loops = b.loops[:len(b.loops)-1]
}

func (b *fb) selectStmt(s *ast.SelectStmt) {
	type pending struct {
		clause *ast.CommClause
		c      SelCase
		lhs    []ast.Expr
		define bool
	}
	var cases []pending
	var deflt *ast.CommClause
	for _, c := range s.Body.List {
		cc := c.(*ast.CommClause)
		if cc.Comm == nil {
			deflt = cc
			continue
		}
		b.pos(cc)
		p := pending{clause: cc}
		recvOf := func(e ast.Expr) *ast.UnaryExpr {
			u, ok := e.(*ast.UnaryExpr)
			if !ok || u.Op != token.ARROW {
				b.l.fail(cc, "this select case")
			}
			return u
		}
		var u *ast.UnaryExpr
		switch comm := cc.Comm.(type) {
		case *ast.SendStmt:
			p.c = SelCase{Send: true, Ch: b.expr(comm.Chan), Val: b.expr(comm.Value)}
		case *ast.ExprStmt:
			u = recvOf(comm.X)
		case *ast.AssignStmt:
			u = recvOf(comm.Rhs[0])
			p.lhs, p.define = comm.Lhs, comm.Tok == token.DEFINE
		}
		if u != nil {
			if call, ok := u.X.(*ast.CallExpr); ok {
				if b.isTimeAfter(call) {
					p.c = SelCase{Timeout: true}
					cases = append(cases, p)
					continue
				}
			}
			p.c = SelCase{Ch: b.expr(u.X), Zero: b.zero(u, b.typeOf(u.X).Underlying().(*types.Chan).Elem())}
			if len(p.lhs) > 0 {
				p.c.Dst = b.temp(b.zero(u, b.typeOf(u.X).Underlying().(*types.Chan).Elem()))
			}
			if len(p.lhs) > 1 {
				p.c.Ok = b.temp(false)
			}
		}
		cases = append(cases, p)
	}
	b.pos(s)
	sel := b.emit(&Instr{Op: OpSelect, Else: -1})
	lp := &loop{isSwitch: true}
	b.loops = append(b.loops, lp)
	var ends []int
	body := func(stmts []ast.Stmt) {
		for _, st := range stmts {
			b.stmt(st)
		}
		ends = append(ends, b.emit(&Instr{Op: OpJump}))
	}
	var out []SelCase
	for _, p := range cases {
		p.c.Next = b.here()
		out = append(out, p.c)
		b.pos(p.clause)
		for i, lhs := range p.lhs {
			v := Local{p.c.Dst}
			if i == 1 {
				v = Local{p.c.Ok}
			}
			id, isID := lhs.(*ast.Ident)
			if isID && id.Name == "_" {
				continue
			}
			if p.define && isID {
				b.define(id, v)
			} else {
				b.store(b.loc(lhs), v)
			}
		}
		body(p.clause.Body)
	}
	b.fn.Instrs[sel].Cases = out
	if deflt != nil {
		b.fn.Instrs[sel].Else = b.here()
		b.pos(deflt)
		body(deflt.Body)
	}
	b.patch(ends, b.here())
	b.patch(lp.brk, b.here())
	b.loops = b.loops[:len(b.loops)-1]
}
