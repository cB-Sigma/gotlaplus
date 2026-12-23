package gosrc

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

type deferred struct {
	fn   string
	args []Value
	site *Instr
}

type frame struct {
	fn     *Func
	pc     int // index into fn.Instrs, or -1 while returning
	locals map[string]Value
	defers []deferred
	ret    []Value
	// site is the instruction that started this frame: a call, a go
	// statement or a defer. It is not part of the state.
	site *Instr
}

type goroutine struct {
	id    string
	stack []*frame
	n     int     // heap objects and channels created so far
	kids  int     // goroutines started so far
	ret   []Value // results of the call that just returned
	pan   Value   // the value of a panic that is unwinding the stack, or nil
	panic string  // set once it has panicked for good
}

type chanState struct {
	cap    int
	buf    Seq
	closed bool
	// mode is 1 for the channel of a timer that can still fire and 2 for a
	// running ticker's: a receive from it can succeed at any moment.
	mode int
}

// State is one snapshot of the program.
type State struct {
	globals map[string]Value
	heap    map[string]Value
	chans   map[string]chanState
	gs      map[string]*goroutine
}

func (s *State) clone() *State {
	c := &State{globals: make(map[string]Value, len(s.globals)), heap: make(map[string]Value, len(s.heap)),
		chans: make(map[string]chanState, len(s.chans)), gs: make(map[string]*goroutine, len(s.gs))}
	for k, v := range s.globals {
		c.globals[k] = v
	}
	for k, v := range s.heap {
		c.heap[k] = v
	}
	for k, v := range s.chans {
		c.chans[k] = v
	}
	for k, v := range s.gs {
		c.gs[k] = v
	}
	return c
}

// own returns a goroutine of s that is safe to modify, with its top frame.
func (s *State) own(id string) (*goroutine, *frame) {
	g := *s.gs[id]
	g.stack = append([]*frame(nil), g.stack...)
	top := *g.stack[len(g.stack)-1]
	top.locals = make(map[string]Value, len(top.locals))
	for k, v := range g.stack[len(g.stack)-1].locals {
		top.locals[k] = v
	}
	g.stack[len(g.stack)-1] = &top
	s.gs[id] = &g
	return &g, &top
}

func (s *State) key(p *Program) string {
	var b strings.Builder
	for _, g := range p.Globals {
		encode(&b, s.globals[g.Name])
		b.WriteByte(';')
	}
	b.WriteByte('|')
	for _, id := range sortedKeys(s.heap) {
		b.WriteString(id)
		b.WriteByte('=')
		encode(&b, s.heap[id])
	}
	b.WriteByte('|')
	for _, id := range sortedKeys(s.chans) {
		c := s.chans[id]
		fmt.Fprintf(&b, "%s=%d,%v,%d,", id, c.cap, c.closed, c.mode)
		encode(&b, c.buf)
	}
	b.WriteByte('|')
	for _, id := range sortedKeys(s.gs) {
		g := s.gs[id]
		fmt.Fprintf(&b, "%s:%d:%d:%v", id, g.n, g.kids, g.panic != "")
		encode(&b, Seq(g.ret))
		if g.pan != nil {
			b.WriteByte('!')
			encode(&b, g.pan)
		}
		for _, f := range g.stack {
			fmt.Fprintf(&b, "<%s@%d", f.fn.Name, f.pc)
			for _, l := range f.fn.Locals {
				encode(&b, f.locals[l.Name])
				b.WriteByte(',')
			}
			for _, d := range f.defers {
				b.WriteString(d.fn)
				encode(&b, Seq(d.args))
			}
			b.WriteByte('^')
			encode(&b, Seq(f.ret))
			b.WriteByte('>')
		}
		b.WriteByte(';')
	}
	return b.String()
}

// Step describes one transition, for traces.
type Step struct {
	G       string // goroutine ID
	Label   string
	Line    int
	File    string
	Src     string
	Note    string // what happened, when the source line alone does not say
	Partner string // the other goroutine of an unbuffered channel hand-off
}

type succ struct {
	s    *State
	step Step
}

// Machine runs a Program.
type Machine struct {
	P    *Program
	init *State
}

func (m *Machine) newFrame(fn string, args []Value) *frame {
	f := m.P.Funcs[fn]
	if f == nil {
		panic("gosrc: no function " + fn)
	}
	fr := &frame{fn: f, locals: make(map[string]Value, len(f.Locals))}
	for _, l := range f.Locals {
		fr.locals[l.Name] = l.Zero
	}
	for i, p := range f.Params {
		fr.locals[p] = args[i]
	}
	fr.ret = f.ZeroRets
	return fr
}

// Initial runs the package's initialisers and returns the first state.
func (m *Machine) Initial() (*State, error) {
	if m.init != nil {
		return m.init.clone(), nil
	}
	s := &State{globals: map[string]Value{}, heap: map[string]Value{}, chans: map[string]chanState{}, gs: map[string]*goroutine{}}
	for _, g := range m.P.Globals {
		s.globals[g.Name] = g.Init
	}
	for id, v := range m.P.Heap {
		s.heap[id] = v
	}
	s.gs["0"] = &goroutine{id: "0", stack: []*frame{m.newFrame("$init", nil)}}
	n := 0
	for steps := 0; s.gs["0"] != nil; steps++ {
		n = s.gs["0"].n
		next := m.successors(s)
		if len(next) == 0 {
			return nil, fmt.Errorf("package initialisation blocks for ever")
		}
		s = next[0].s
		if g := s.gs["0"]; g != nil && g.panic != "" {
			return nil, fmt.Errorf("package initialisation panics: %s", g.panic)
		}
		if steps > 1_000_000 {
			return nil, fmt.Errorf("package initialisation does not finish")
		}
		if len(s.gs) > 1 {
			return nil, fmt.Errorf("package initialisation starts goroutines, which is not supported")
		}
	}
	// Freeze what initialisation built as the program's starting point.
	for _, g := range m.P.Globals {
		g.Init = s.globals[g.Name]
	}
	m.P.Heap = s.heap
	m.P.Chans = s.chans
	if m.P.API {
		for i := 0; i < m.P.Callers; i++ {
			id := fmt.Sprint(i)
			s.gs[id] = &goroutine{id: id, stack: []*frame{m.newFrame("$caller", nil)}}
		}
		s.gs["0"].n = n
	} else {
		s.gs["0"] = &goroutine{id: "0", n: n, stack: []*frame{m.newFrame("main", nil)}}
	}
	m.P.MainN = n
	m.init = s
	return s.clone(), nil
}

// ---- evaluation ----

type env struct {
	s *State
	f *frame
}

func (e env) eval(x Expr) Value {
	switch x := x.(type) {
	case Const:
		return x.V
	case StrLit:
		return strSeq(x.S)
	case Local:
		v, ok := e.f.locals[x.Name]
		if !ok {
			panic("gosrc: no local " + x.Name)
		}
		return v
	case Bin:
		switch x.Op {
		case "&&":
			return e.eval(x.X).(bool) && e.eval(x.Y).(bool)
		case "||":
			return e.eval(x.X).(bool) || e.eval(x.Y).(bool)
		case "==":
			return valuesEqual(e.eval(x.X), e.eval(x.Y))
		case "!=":
			return !valuesEqual(e.eval(x.X), e.eval(x.Y))
		case "++":
			return append(append(Seq(nil), e.eval(x.X).(Seq)...), e.eval(x.Y).(Seq)...)
		case "s<":
			return seqLess(e.eval(x.X).(Seq), e.eval(x.Y).(Seq))
		case "s<=":
			return !seqLess(e.eval(x.Y).(Seq), e.eval(x.X).(Seq))
		case "s>":
			return seqLess(e.eval(x.Y).(Seq), e.eval(x.X).(Seq))
		case "s>=":
			return !seqLess(e.eval(x.X).(Seq), e.eval(x.Y).(Seq))
		}
		a, b := e.eval(x.X), e.eval(x.Y)
		if strings.HasPrefix(x.Op, "f") {
			p, q := a.(Rec), b.(Rec)
			pn, pd, qn, qd := p.Vals[0].(int), p.Vals[1].(int), q.Vals[0].(int), q.Vals[1].(int)
			switch x.Op {
			case "f+":
				return ratValue(pn*qd+qn*pd, pd*qd)
			case "f-":
				return ratValue(pn*qd-qn*pd, pd*qd)
			case "f*":
				return ratValue(pn*qn, pd*qd)
			case "f/":
				return ratValue(pn*qd, pd*qn)
			case "f<":
				return pn*qd < qn*pd
			case "f<=":
				return pn*qd <= qn*pd
			case "f>":
				return pn*qd > qn*pd
			case "f>=":
				return pn*qd >= qn*pd
			}
		}
		if as, ok := a.(string); ok {
			bs := b.(string)
			switch x.Op {
			case "<":
				return as < bs
			case "<=":
				return as <= bs
			case ">":
				return as > bs
			case ">=":
				return as >= bs
			}
		}
		ai, bi := a.(int), b.(int)
		switch x.Op {
		case "+":
			return ai + bi
		case "-":
			return ai - bi
		case "*":
			return ai * bi
		case "/":
			return ai / bi
		case "%":
			return ai % bi
		case "<":
			return ai < bi
		case "<=":
			return ai <= bi
		case ">":
			return ai > bi
		case ">=":
			return ai >= bi
		}
	case Un:
		if x.Op == "!" {
			return !e.eval(x.X).(bool)
		}
		return -e.eval(x.X).(int)
	case Field:
		return e.eval(x.X).(Rec).get(x.Name)
	case Index:
		return e.eval(x.X).(Seq)[e.eval(x.I).(int)]
	case Len:
		return len(e.eval(x.X).(Seq))
	case Append:
		out := append(Seq(nil), e.eval(x.X).(Seq)...)
		for _, el := range x.Elems {
			out = append(out, e.eval(el))
		}
		return out
	case Concat:
		return append(append(Seq(nil), e.eval(x.X).(Seq)...), e.eval(x.Y).(Seq)...)
	case Slice:
		s := e.eval(x.X).(Seq)
		lo, hi := 0, len(s)
		if x.Lo != nil {
			lo = e.eval(x.Lo).(int)
		}
		if x.Hi != nil {
			hi = e.eval(x.Hi).(int)
		}
		return append(Seq(nil), s[lo:hi]...)
	case MkRec:
		r := Rec{Keys: x.Keys, Vals: make([]Value, len(x.Vals))}
		for i, v := range x.Vals {
			r.Vals[i] = e.eval(v)
		}
		return r
	case MkSeq:
		s := make(Seq, len(x.Elems))
		for i, v := range x.Elems {
			s[i] = e.eval(v)
		}
		return s
	case Repeat:
		n := e.eval(x.N).(int)
		if n < 0 {
			panic(runtimeError("makeslice: len out of range"))
		}
		s := make(Seq, n)
		v := e.eval(x.V)
		for i := range s {
			s[i] = v
		}
		return s
	case With:
		return putPath(e.eval(x.X), e.path(x.Path), e.eval(x.V))
	case PtrAdd:
		p := e.eval(x.X).(Ptr)
		return Ptr{ID: p.ID, Path: append(append([]any(nil), p.Path...), e.path(x.Path)...)}
	case Sprintf:
		if x.Kinds == nil {
			// Only a panic message is built this way; it is shown, never
			// compared.
			args := make([]any, len(x.Args))
			for i, a := range x.Args {
				args[i] = showValue(e.eval(a))
			}
			return fmt.Sprintf(x.Format, args...)
		}
		pieces, _ := formatPieces(x.Format)
		var out Seq
		n := 0
		for _, p := range pieces {
			if p.verb == 0 {
				out = append(out, strSeq(p.text)...)
				continue
			}
			v := e.eval(x.Args[n])
			n++
			switch v := v.(type) {
			case int:
				out = append(out, digits(v)...)
			case bool:
				out = append(out, strSeq(fmt.Sprint(v))...)
			case Seq:
				if p.verb == 'q' {
					out = append(append(append(out, int('"')), v...), int('"'))
				} else {
					out = append(out, v...)
				}
			}
		}
		if out == nil {
			out = Seq{}
		}
		return out
	case Cond:
		if e.eval(x.C).(bool) {
			return e.eval(x.A)
		}
		return e.eval(x.B)
	case Read:
		return e.read(x.Loc)
	case MkMap:
		m := MapVal{}
		for i := range x.Keys {
			m = m.with(e.eval(x.Keys[i]), e.eval(x.Vals[i]))
		}
		return m
	case SetEmpty:
		return len(e.eval(x.X).(SetVal)) == 0
	case SetWithout:
		var out SetVal
		drop := keyOf(e.eval(x.E))
		for _, el := range e.eval(x.X).(SetVal) {
			if keyOf(el) != drop {
				out = append(out, el)
			}
		}
		return out
	}
	panic(fmt.Sprintf("gosrc: cannot evaluate %T", x))
}

// mapKey and pseudo are path elements that only maps have.
type mapKey struct{ key, zero Value }
type pseudo string

func (e env) path(p []PathElem) []any {
	out := make([]any, len(p))
	for i, el := range p {
		switch {
		case el.Field != "":
			out[i] = el.Field
		case el.Key != nil:
			out[i] = mapKey{e.eval(el.Key), el.Zero}
		case el.Pseudo != "":
			out[i] = pseudo(el.Pseudo)
		default:
			out[i] = e.eval(el.Index).(int)
		}
	}
	return out
}

// A sync.Cond's lock is a sync.Locker: a *sync.Mutex, a *sync.RWMutex (its
// write lock) or the read side of one, from RLocker.
func (e env) lockerState(l Rec) (Value, *Loc) {
	loc := &Loc{Kind: LPtr, Ptr: Const{l.get("val")}}
	return e.read(loc), loc
}

func (e env) lockerHeld(l Rec) bool {
	v, _ := e.lockerState(l)
	switch l.get("type") {
	case "*sync.Mutex":
		return v.(bool)
	case "*sync.RWMutex":
		return v.(Rec).get("w").(bool)
	case "*sync.rlocker":
		return v.(Rec).get("r").(int) > 0
	}
	panic(runtimeError("sync.Cond with a Locker gotlaplus does not know"))
}

func (e env) lockerFree(l Rec) bool {
	v, _ := e.lockerState(l)
	switch l.get("type") {
	case "*sync.Mutex":
		return !v.(bool)
	case "*sync.RWMutex":
		return !v.(Rec).get("w").(bool) && v.(Rec).get("r").(int) == 0
	}
	return !v.(Rec).get("w").(bool) && v.(Rec).get("want").(int) == 0
}

func (e env) lockerSet(l Rec, on bool) {
	v, loc := e.lockerState(l)
	switch l.get("type") {
	case "*sync.Mutex":
		e.write(loc, on)
	case "*sync.RWMutex":
		e.write(loc, v.(Rec).with("w", on))
	default:
		n := v.(Rec).get("r").(int)
		if on {
			n++
		} else {
			n--
		}
		e.write(loc, v.(Rec).with("r", n))
	}
}

// segment is the elements a slice covers.
func (e env) segment(sl Rec) Seq {
	n := sl.Vals[2].(int)
	if n == 0 {
		return Seq{}
	}
	arr, off := sl.Vals[0].(Ptr), sl.Vals[1].(int)
	whole := getPath(e.s.heap[arr.ID], arr.Path).(Seq)
	return append(Seq(nil), whole[off:off+n]...)
}

// overwrite replaces the elements of the array at arr from index at.
func (e env) overwrite(arr Ptr, at int, vals Seq) {
	whole := append(Seq(nil), getPath(e.s.heap[arr.ID], arr.Path).(Seq)...)
	copy(whole[at:], vals)
	e.s.heap[arr.ID] = putPath(e.s.heap[arr.ID], arr.Path, whole)
}

// source is what an append or a copy takes its values from.
func (e env) source(in *Instr) Seq {
	switch in.Fn {
	case "slice":
		return e.segment(e.eval(in.Y).(Rec))
	case "seq":
		return e.eval(in.Y).(Seq)
	}
	vals := make(Seq, len(in.Args))
	for i, a := range in.Args {
		vals[i] = e.eval(a)
	}
	return vals
}

func getPath(v Value, path []any) Value {
	for _, p := range path {
		switch p := p.(type) {
		case string:
			v = v.(Rec).get(p)
		case int:
			v = v.(Seq)[p]
		case mapKey:
			m, _ := v.(MapVal) // a nil map reads as empty
			if i := m.find(p.key); i >= 0 {
				v = m.Vals[i]
			} else {
				v = p.zero
			}
		case pseudo:
			m, _ := v.(MapVal)
			if p == "len" {
				v = len(m.Keys)
			} else {
				v = SetVal(append([]Value(nil), m.Keys...))
			}
		}
	}
	return v
}

func putPath(v Value, path []any, x Value) Value {
	if len(path) == 0 {
		return x
	}
	switch p := path[0].(type) {
	case string:
		r := v.(Rec)
		return r.with(p, putPath(r.get(p), path[1:], x))
	case int:
		s := append(Seq(nil), v.(Seq)...)
		s[p] = putPath(s[p], path[1:], x)
		return s
	case mapKey:
		m := v.(MapVal)
		old := p.zero
		if i := m.find(p.key); i >= 0 {
			old = m.Vals[i]
		}
		return m.with(p.key, putPath(old, path[1:], x))
	}
	panic("gosrc: bad path")
}

func (e env) read(l *Loc) Value {
	path := e.path(l.Path)
	switch l.Kind {
	case LGlobal:
		return getPath(e.s.globals[l.Name], path)
	case LLocal:
		return getPath(e.f.locals[l.Name], path)
	}
	p := e.eval(l.Ptr).(Ptr)
	return getPath(e.s.heap[p.ID], append(append([]any(nil), p.Path...), path...))
}

func (e env) write(l *Loc, v Value) {
	path := e.path(l.Path)
	switch l.Kind {
	case LGlobal:
		e.s.globals[l.Name] = putPath(e.s.globals[l.Name], path, v)
	case LLocal:
		e.f.locals[l.Name] = putPath(e.f.locals[l.Name], path, v)
	default:
		p := e.eval(l.Ptr).(Ptr)
		e.s.heap[p.ID] = putPath(e.s.heap[p.ID], append(append([]any(nil), p.Path...), path...), v)
	}
}

// ---- stepping ----

func (m *Machine) instr(g *goroutine) *Instr {
	top := g.stack[len(g.stack)-1]
	if top.pc < 0 {
		return nil
	}
	return top.fn.Instrs[top.pc]
}

func (m *Machine) local(g *goroutine) bool {
	if g.panic != "" {
		return false
	}
	in := m.instr(g)
	return in == nil || !in.Visible()
}

// successors returns every state reachable in one step. A goroutine whose
// next step is invisible to the others always goes first, alone: such steps
// commute with everything, so nothing is lost and far fewer states are
// visited.
func (m *Machine) successors(s *State) []succ {
	ids := sortedKeys(s.gs)
	sort.Slice(ids, func(i, j int) bool { return idLess(ids[i], ids[j]) })
	for _, id := range ids {
		if m.local(s.gs[id]) {
			return m.stepLocal(s, id)
		}
	}
	var out []succ
	for _, id := range ids {
		if s.gs[id].panic == "" {
			out = append(out, m.stepVisible(s, id, ids)...)
		}
	}
	return out
}

func (m *Machine) describe(g *goroutine, in *Instr, note string) Step {
	st := Step{G: g.id, Note: note}
	if in != nil {
		st.Label = in.Label
		shown := m.shown(g, in)
		st.Line, st.File, st.Src = shown.Pos.Line, shown.Pos.Filename, shown.Src
	}
	return st
}

func builtIn(in *Instr) bool { return strings.HasPrefix(in.Pos.Filename, "gotlaplus/") }

// shown is the instruction to show for a step: the step itself, or, when it
// is inside one of gotlaplus's own packages, the user's line that called
// into it.
func (m *Machine) shown(g *goroutine, in *Instr) *Instr {
	if !builtIn(in) {
		return in
	}
	for i := len(g.stack) - 1; i >= 0; i-- {
		if site := g.stack[i].site; site != nil && !builtIn(site) {
			return site
		}
	}
	return in
}

// guarded runs body on a copy of s for goroutine id. A failed check or a
// runtime error in body becomes a panic of that goroutine.
func (m *Machine) guarded(s *State, id string, in *Instr, body func(ns *State, g *goroutine, f *frame, e env) string) succ {
	ns := s.clone()
	g, f := ns.own(id)
	e := env{ns, f}
	note := ""
	var thrown Value // the value of an explicit panic
	fail := func(msg string) succ {
		ns := s.clone()
		g, f := ns.own(id)
		if m.canRecover(g) {
			// Unwind: run this frame's deferred calls, one of which may
			// recover.
			g.pan = thrown
			if thrown == nil {
				g.pan = Rec{Keys: ifaceKeys, Vals: []Value{"runtime.Error", msg}}
			}
			f.pc = -1
			return succ{ns, m.describe(g, in, "panic: "+msg+" (deferred calls run)")}
		}
		g.panic = msg
		return succ{ns, m.describe(g, in, "panic: "+msg)}
	}
	var failed *succ
	func() {
		defer func() {
			if r := recover(); r != nil {
				if re, ok := r.(runtimeError); ok {
					out := fail("runtime error: " + string(re))
					failed = &out
					return
				}
				panic(r)
			}
		}()
		for _, c := range in.Checks {
			if !e.eval(c.Cond).(bool) {
				out := fail("runtime error: " + c.Msg)
				failed = &out
				return
			}
		}
		if in.Op == OpPanic {
			thrown = e.eval(in.X)
		}
		note = body(ns, g, f, e)
	}()
	if failed != nil {
		return *failed
	}
	if strings.HasPrefix(note, "panic: ") {
		return fail(strings.TrimPrefix(note, "panic: "))
	}
	return succ{ns, m.describe(g, in, note)}
}

func (m *Machine) stepLocal(s *State, id string) []succ {
	g0 := s.gs[id]
	in := m.instr(g0)
	if in == nil {
		// Returning: run the next deferred call, or pop the frame.
		ns := s.clone()
		g, f := ns.own(id)
		st := Step{G: id, Note: "return"}
		if n := len(f.defers); n > 0 {
			d := f.defers[n-1]
			f.defers = f.defers[: n-1 : n-1]
			g.stack = append(g.stack, m.newFrame(d.fn, d.args))
			g.stack[len(g.stack)-1].site = d.site
			st.Note = "run deferred call"
			return []succ{{ns, st}}
		}
		if g.pan != nil {
			// The panic was not recovered here: carry on in the caller.
			if len(g.stack) == 1 {
				g.panic = panicText(g.pan)
				st.Note = "panic: " + g.panic
				return []succ{{ns, st}}
			}
			g.stack = g.stack[:len(g.stack)-1]
			caller := *g.stack[len(g.stack)-1]
			caller.pc = -1
			g.stack[len(g.stack)-1] = &caller
			st.Note = "the panic continues in the caller"
			return []succ{{ns, st}}
		}
		if f.fn.Exit >= 0 {
			f.pc = f.fn.Exit
			return []succ{{ns, st}}
		}
		m.leave(ns, g, f, &st)
		return []succ{{ns, st}}
	}
	if !isSimple(in.Op) {
		// An operation that would normally be a step of its own, inside a
		// function that runs as one step.
		ids := sortedKeys(s.gs)
		out := m.stepVisible(s, id, ids)
		if len(out) == 0 {
			panic("gosrc: " + in.Label + " blocks inside a function that must run as one step")
		}
		return out[:1]
	}
	return []succ{m.guarded(s, id, in, m.simple(in))}
}

func isSimple(op Op) bool {
	switch op {
	case OpAssign, OpLoad, OpStore, OpJump, OpIf, OpCall, OpRet, OpGo, OpDefer, OpNew, OpMakeChan, OpPanic,
		OpResults, OpRecover, OpExit, OpSeg, OpAppend, OpCopy, OpDelete, OpChanLen, OpArm:
		return true
	}
	return false
}

// leave pops g's top frame f, handing its results to the caller. The
// goroutine ends with its last frame.
func (m *Machine) leave(ns *State, g *goroutine, f *frame, st *Step) {
	g.stack = g.stack[:len(g.stack)-1]
	if len(g.stack) == 0 {
		delete(ns.gs, g.id)
		st.Note = "goroutine ends"
		return
	}
	g.ret = f.ret
}

func (m *Machine) canRecover(g *goroutine) bool {
	for _, f := range g.stack {
		for _, d := range f.defers {
			if fn := m.P.Funcs[d.fn]; fn != nil && fn.Recovers {
				return true
			}
		}
	}
	return false
}

// simple executes an instruction that has one outcome and cannot block.
func (m *Machine) simple(in *Instr) func(ns *State, g *goroutine, f *frame, e env) string {
	return func(ns *State, g *goroutine, f *frame, e env) string {
		f.pc = in.Next
		switch in.Op {
		case OpAssign:
			f.locals[in.Dst] = e.eval(in.X)
		case OpLoad:
			if in.Dst != "" {
				f.locals[in.Dst] = e.read(in.Loc)
			}
			if in.Ok != "" {
				p := e.eval(in.Loc.Ptr).(Ptr)
				m, _ := ns.heap[p.ID].(MapVal)
				f.locals[in.Ok] = m.find(e.eval(in.Loc.Path[0].Key)) >= 0
			}
		case OpArm:
			ch := e.eval(in.X).(Chan)
			c := ns.chans[ch.ID]
			f.locals[in.Dst] = c.mode > 0
			c.mode = map[string]int{"timer": 1}[in.Fn]
			ns.chans[ch.ID] = c
		case OpChanLen:
			f.locals[in.Dst] = 0
			if ch := e.eval(in.X).(Chan); ch.ID != "" {
				c := ns.chans[ch.ID]
				f.locals[in.Dst] = len(c.buf)
				if in.Fn == "cap" {
					f.locals[in.Dst] = c.cap
				}
			}
		case OpSeg:
			f.locals[in.Dst] = e.segment(e.eval(in.X).(Rec))
		case OpAppend:
			sl := e.eval(in.X).(Rec)
			vals := e.source(in)
			arr, off, n, c := sl.Vals[0].(Ptr), sl.Vals[1].(int), sl.Vals[2].(int), sl.Vals[3].(int)
			if n+len(vals) <= c {
				// There is room: write into the array, where other slices of
				// it will see the new elements.
				if len(vals) > 0 {
					e.overwrite(arr, off+n, vals)
				}
				f.locals[in.Dst] = Rec{Keys: sliceKeys, Vals: []Value{arr, off, n + len(vals), c}}
				break
			}
			grown := max(2*c, n+len(vals))
			fresh := append(append(Seq(nil), e.segment(sl)...), vals...)
			for len(fresh) < grown {
				fresh = append(fresh, in.Zero)
			}
			g.n++
			oid := fmt.Sprintf("%s.%d", g.id, g.n)
			ns.heap[oid] = fresh
			f.locals[in.Dst] = Rec{Keys: sliceKeys, Vals: []Value{Ptr{ID: oid}, 0, n + len(vals), grown}}
		case OpCopy:
			dst := e.eval(in.X).(Rec)
			src := e.source(in)
			k := min(dst.Vals[2].(int), len(src))
			if k > 0 {
				e.overwrite(dst.Vals[0].(Ptr), dst.Vals[1].(int), src[:k])
			}
			f.locals[in.Dst] = k
		case OpDelete:
			if p := e.eval(in.Loc.Ptr).(Ptr); p.ID != "" {
				ns.heap[p.ID] = ns.heap[p.ID].(MapVal).without(e.eval(in.Loc.Path[0].Key))
			}
		case OpStore:
			e.write(in.Loc, e.eval(in.X))
		case OpJump:
		case OpIf:
			if !e.eval(in.X).(bool) {
				f.pc = in.Else
			}
		case OpCall:
			fn, args := m.callee(in, e)
			g.stack = append(g.stack, m.newFrame(fn, args))
			g.stack[len(g.stack)-1].site = in
		case OpResults:
			for i, dst := range in.Rets {
				f.locals[dst] = g.ret[i]
			}
			g.ret = nil
		case OpRet:
			f.ret = make([]Value, len(in.Args))
			for i, a := range in.Args {
				f.ret[i] = e.eval(a)
			}
			f.pc = -1
		case OpGo:
			fn, args := m.callee(in, e)
			g.kids++
			child := fmt.Sprintf("%s.%d", g.id, g.kids)
			ns.gs[child] = &goroutine{id: child, stack: []*frame{m.newFrame(fn, args)}}
			ns.gs[child].stack[0].site = m.shown(g, in)
			return "start " + goroutineName(m.P, child)
		case OpDefer:
			fn, args := m.callee(in, e)
			f.defers = append(f.defers[:len(f.defers):len(f.defers)], deferred{fn, args, in})
		case OpNew:
			g.n++
			oid := fmt.Sprintf("%s.%d", g.id, g.n)
			ns.heap[oid] = e.eval(in.X)
			f.locals[in.Dst] = Ptr{ID: oid}
		case OpMakeChan:
			n := e.eval(in.X).(int)
			g.n++
			cid := fmt.Sprintf("%s.%d", g.id, g.n)
			ns.chans[cid] = chanState{cap: n, buf: Seq{}, mode: map[string]int{"timer": 1, "ticker": 2}[in.Fn]}
			f.locals[in.Dst] = Chan{cid}
		case OpPanic:
			return "panic: " + panicText(e.eval(in.X))
		case OpRecover:
			f.locals[in.Dst] = nilIface()
			if g.pan != nil {
				f.locals[in.Dst] = g.pan
				g.pan = nil
			}
		case OpExit:
			f.ret = make([]Value, len(in.Args))
			for i, a := range in.Args {
				f.ret[i] = e.eval(a)
			}
			var st Step
			m.leave(ns, g, f, &st)
			return st.Note
		default:
			panic(fmt.Sprintf("gosrc: op %d is not local", in.Op))
		}
		return ""
	}
}

// callee resolves the function an instruction calls and its arguments. For
// a function value, the captured variables come first.
func (m *Machine) callee(in *Instr, e env) (string, []Value) {
	fn := in.Fn
	var args []Value
	if fn == "" {
		fv := e.eval(in.X).(Rec)
		fn = fv.get("fn").(string)
		args = append(args, fv.get("env").(Seq)...)
	}
	for _, a := range in.Args {
		args = append(args, e.eval(a))
	}
	return fn, args
}

func hasWaiter(ws Seq, id string) bool {
	for _, w := range ws {
		if string(w.(GID)) == id {
			return true
		}
	}
	return false
}

func (m *Machine) stepVisible(s *State, id string, ids []string) []succ {
	g0 := s.gs[id]
	f0 := g0.stack[len(g0.stack)-1]
	in := m.instr(g0)
	e0 := env{s, f0}
	one := func(body func(ns *State, g *goroutine, f *frame, e env) string) []succ {
		return []succ{m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
			f.pc = in.Next
			return body(ns, g, f, e)
		})}
	}
	// peek evaluates against the current state; a failing check means the
	// step is a panic, which guarded reports.
	checksPass := func() (ok bool) {
		defer func() {
			if r := recover(); r != nil {
				if _, isRT := r.(runtimeError); isRT {
					ok = false
					return
				}
				panic(r)
			}
		}()
		for _, c := range in.Checks {
			if !e0.eval(c.Cond).(bool) {
				return false
			}
		}
		return true
	}
	if in.Op != OpSelect && in.Op != OpPick && !checksPass() {
		return one(func(*State, *goroutine, *frame, env) string { return "" })
	}
	switch in.Op {
	case OpLoad, OpStore, OpAssign, OpIf, OpDelete, OpSeg, OpAppend, OpCopy, OpCall, OpChanLen, OpArm:
		return []succ{m.guarded(s, id, in, m.simple(in))}
	case OpChooseFrom:
		var out []succ
		for _, el := range e0.eval(in.X).(SetVal) {
			out = append(out, m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
				f.pc = in.Next
				f.locals[in.Dst] = el
				return fmt.Sprintf("key %v", el)
			}))
		}
		return out
	case OpChoose:
		n := e0.eval(in.X).(int)
		var out []succ
		for i := 0; i < n; i++ {
			out = append(out, m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
				f.pc = in.Next
				f.locals[in.Dst] = i
				return fmt.Sprintf("chose %d", i)
			}))
		}
		return out
	case OpPick:
		var out []succ
		for _, alt := range in.Alts {
			out = append(out, m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
				g.stack = append(g.stack, m.newFrame(alt.Fn, alt.Args))
				return "call " + altString(alt)
			}))
		}
		return out
	case OpLock:
		cur := e0.read(in.Loc)
		if rw, ok := cur.(Rec); ok {
			if rw.get("w").(bool) || rw.get("r").(int) > 0 {
				return nil
			}
			return one(func(ns *State, g *goroutine, f *frame, e env) string {
				e.write(in.Loc, rw.with("w", true).with("want", rw.get("want").(int)-1))
				return ""
			})
		}
		if cur.(bool) {
			return nil
		}
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			e.write(in.Loc, true)
			return ""
		})
	case OpUnlock:
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			cur := e.read(in.Loc)
			if rw, ok := cur.(Rec); ok {
				if !rw.get("w").(bool) {
					return "panic: sync: Unlock of unlocked RWMutex"
				}
				e.write(in.Loc, rw.with("w", false))
				return ""
			}
			if !cur.(bool) {
				return "panic: sync: unlock of unlocked mutex"
			}
			e.write(in.Loc, false)
			return ""
		})
	case OpWLockWant:
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			rw := e.read(in.Loc).(Rec)
			e.write(in.Loc, rw.with("want", rw.get("want").(int)+1))
			return ""
		})
	case OpRLock:
		rw := e0.read(in.Loc).(Rec)
		if rw.get("w").(bool) || rw.get("want").(int) > 0 {
			return nil
		}
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			e.write(in.Loc, rw.with("r", rw.get("r").(int)+1))
			return ""
		})
	case OpRUnlock:
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			rw := e.read(in.Loc).(Rec)
			if rw.get("r").(int) == 0 {
				return "panic: sync: RUnlock of unlocked RWMutex"
			}
			e.write(in.Loc, rw.with("r", rw.get("r").(int)-1))
			return ""
		})
	case OpWgAdd:
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			n := e.read(in.Loc).(int) + e.eval(in.X).(int)
			if n < 0 {
				return "panic: sync: negative WaitGroup counter"
			}
			e.write(in.Loc, n)
			return ""
		})
	case OpWgWait:
		if e0.read(in.Loc).(int) != 0 {
			return nil
		}
		return one(func(*State, *goroutine, *frame, env) string { return "" })
	case OpCondWait1:
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			c := e.read(in.Loc).(Rec)
			if !e.lockerHeld(c.get("L").(Rec)) {
				return "panic: sync: unlock of unlocked mutex"
			}
			e.lockerSet(c.get("L").(Rec), false)
			e.write(in.Loc, c.with("waiters", append(append(Seq(nil), c.get("waiters").(Seq)...), GID(g.id))))
			return ""
		})
	case OpCondWait2:
		c := e0.read(in.Loc).(Rec)
		if hasWaiter(c.get("waiters").(Seq), id) || !e0.lockerFree(c.get("L").(Rec)) {
			return nil
		}
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			e.lockerSet(c.get("L").(Rec), true)
			return ""
		})
	case OpSignal:
		c := e0.read(in.Loc).(Rec)
		ws := c.get("waiters").(Seq)
		if len(ws) == 0 {
			return one(func(*State, *goroutine, *frame, env) string { return "nobody is waiting" })
		}
		var out []succ
		for i := range ws {
			out = append(out, m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
				f.pc = in.Next
				rest := append(append(Seq(nil), ws[:i]...), ws[i+1:]...)
				e.write(in.Loc, c.with("waiters", rest))
				return "wake " + goroutineName(m.P, string(ws[i].(GID)))
			}))
		}
		return out
	case OpBroadcast:
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			e.write(in.Loc, e.read(in.Loc).(Rec).with("waiters", Seq{}))
			return ""
		})
	case OpOnceEnter:
		switch e0.read(in.Loc).(int) {
		case 1:
			return nil
		case 0:
			return one(func(ns *State, g *goroutine, f *frame, e env) string {
				e.write(in.Loc, 1)
				f.locals[in.Dst] = true
				return ""
			})
		}
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			f.locals[in.Dst] = false
			return ""
		})
	case OpOnceLeave:
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			e.write(in.Loc, 2)
			return ""
		})
	case OpClose:
		return one(func(ns *State, g *goroutine, f *frame, e env) string {
			ch := e.eval(in.X).(Chan)
			if ch.ID == "" {
				return "panic: close of nil channel"
			}
			c := ns.chans[ch.ID]
			if c.closed {
				return "panic: close of closed channel"
			}
			c.closed = true
			ns.chans[ch.ID] = c
			return ""
		})
	case OpSelect:
		return m.stepSelect(s, id, ids, in, e0)
	}
	panic(fmt.Sprintf("gosrc: op %d is not handled", in.Op))
}

func (m *Machine) stepSelect(s *State, id string, ids []string, in *Instr, e0 env) []succ {
	var out []succ
	for ci, c := range in.Cases {
		if c.Timeout {
			out = append(out, m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
				f.pc = c.Next
				return "the timeout fires"
			}))
			continue
		}
		ch := e0.eval(c.Ch).(Chan)
		if ch.ID == "" {
			continue // a nil channel never communicates
		}
		cs := s.chans[ch.ID]
		if c.Send {
			if cs.closed {
				out = append(out, m.guarded(s, id, in, func(*State, *goroutine, *frame, env) string { return "panic: send on closed channel" }))
				continue
			}
			if len(cs.buf) < cs.cap {
				out = append(out, m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
					f.pc = c.Next
					c2 := ns.chans[ch.ID]
					c2.buf = append(append(Seq(nil), c2.buf...), e.eval(c.Val))
					ns.chans[ch.ID] = c2
					return ""
				}))
				continue
			}
			if cs.cap > 0 {
				continue
			}
			// Unbuffered: hand over to any goroutine ready to receive.
			for _, other := range ids {
				h := s.gs[other]
				if other == id || h.panic != "" {
					continue
				}
				hin := m.instr(h)
				if hin == nil || hin.Op != OpSelect {
					continue
				}
				he := env{s, h.stack[len(h.stack)-1]}
				for _, rc := range hin.Cases {
					if rc.Send || rc.Timeout || he.eval(rc.Ch).(Chan).ID != ch.ID {
						continue
					}
					su := m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
						f.pc = c.Next
						v := e.eval(c.Val)
						_, hf := ns.own(other)
						hf.pc = rc.Next
						if rc.Dst != "" {
							hf.locals[rc.Dst] = v
						}
						if rc.Ok != "" {
							hf.locals[rc.Ok] = true
						}
						return ""
					})
					su.step.Partner = other
					out = append(out, su)
					break // a goroutine receives through its first matching case
				}
			}
			continue
		}
		// Receive.
		_ = ci
		if cs.mode > 0 && len(cs.buf) == 0 {
			// A timer or ticker fires: now is as good a moment as any.
			out = append(out, m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
				f.pc = c.Next
				if c.Dst != "" {
					f.locals[c.Dst] = c.Zero
				}
				if c.Ok != "" {
					f.locals[c.Ok] = true
				}
				c2 := ns.chans[ch.ID]
				if c2.mode == 1 {
					c2.mode = 0
					ns.chans[ch.ID] = c2
				}
				return "the timer fires"
			}))
			continue
		}
		if len(cs.buf) > 0 {
			out = append(out, m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
				f.pc = c.Next
				c2 := ns.chans[ch.ID]
				if c.Dst != "" {
					f.locals[c.Dst] = c2.buf[0]
				}
				if c.Ok != "" {
					f.locals[c.Ok] = true
				}
				c2.buf = append(Seq(nil), c2.buf[1:]...)
				ns.chans[ch.ID] = c2
				return ""
			}))
			continue
		}
		if cs.closed {
			out = append(out, m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
				f.pc = c.Next
				if c.Dst != "" {
					f.locals[c.Dst] = c.Zero
				}
				if c.Ok != "" {
					f.locals[c.Ok] = false
				}
				return "the channel is closed"
			}))
		}
	}
	if in.Else >= 0 && len(out) == 0 && !m.canReceiveFromSender(s, id, ids, in, e0) {
		out = append(out, m.guarded(s, id, in, func(ns *State, g *goroutine, f *frame, e env) string {
			f.pc = in.Else
			return "nothing is ready: default"
		}))
	}
	return out
}

// canReceiveFromSender reports whether one of the select's receive cases
// has a sender waiting on an unbuffered channel. That hand-off is generated
// from the sender's side, but it still means the select is not idle.
func (m *Machine) canReceiveFromSender(s *State, id string, ids []string, in *Instr, e0 env) bool {
	for _, c := range in.Cases {
		if c.Send || c.Timeout {
			continue
		}
		ch := e0.eval(c.Ch).(Chan)
		if ch.ID == "" || s.chans[ch.ID].cap > 0 || s.chans[ch.ID].closed {
			continue
		}
		for _, other := range ids {
			h := s.gs[other]
			if other == id || h.panic != "" {
				continue
			}
			hin := m.instr(h)
			if hin == nil || hin.Op != OpSelect {
				continue
			}
			he := env{s, h.stack[len(h.stack)-1]}
			for _, sc := range hin.Cases {
				if sc.Send && he.eval(sc.Ch).(Chan).ID == ch.ID {
					return true
				}
			}
		}
	}
	return false
}

func altString(a Alt) string {
	args := make([]string, len(a.Args))
	for i, v := range a.Args {
		args[i] = fmt.Sprintf("%#v", v)
	}
	if a.Show != "" {
		return a.Show
	}
	return a.Fn + "(" + strings.Join(args, ", ") + ")"
}

// goroutineName is how traces refer to a goroutine.
func goroutineName(p *Program, id string) string {
	if p.API {
		if !strings.Contains(id, ".") {
			if p.Callers == 1 {
				return "caller"
			}
			var n int
			fmt.Sscan(id, &n)
			return fmt.Sprintf("caller%d", n+1)
		}
		return "g" + id
	}
	if id == "0" {
		return "main"
	}
	return "g" + strings.TrimPrefix(id, "0.")
}

// access is a pending read or write of shared memory.
type access struct {
	g      string
	in     *Instr
	write  bool
	atomic bool   // an operation of sync/atomic
	wg     string // "add" for a WaitGroup.Add from zero, "wait" for a Wait
	isMap  bool
	header bool
	root   string
	path   []any
}

// pendingAccess is what goroutine g is about to read or write, if its next
// step touches shared memory and would not panic first.
func (m *Machine) pendingAccess(s *State, g *goroutine) (a access, ok bool) {
	if g.panic != "" {
		return a, false
	}
	in := m.instr(g)
	if in == nil {
		return a, false
	}
	defer func() {
		if r := recover(); r != nil {
			if _, isRT := r.(runtimeError); isRT {
				ok = false
				return
			}
			panic(r)
		}
	}()
	if in.Op == OpSeg || in.Op == OpAppend || in.Op == OpCopy {
		return m.sliceAccess(s, g, in)
	}
	if !in.Atomic && (in.Op == OpWgWait || in.Op == OpWgAdd) {
		// Add from zero must happen before Wait: the two pending at once
		// is the misuse the race detector reports.
		e := env{s, g.stack[len(g.stack)-1]}
		a = access{g: g.id, in: m.shown(g, in), wg: "wait", path: e.path(in.Loc.Path)}
		if in.Op == OpWgAdd {
			if e.read(in.Loc).(int) != 0 || e.eval(in.X).(int) <= 0 {
				return a, false
			}
			a.wg, a.write = "add", true
		}
		if in.Loc.Kind == LGlobal {
			a.root = "G" + in.Loc.Name
			return a, true
		}
		if in.Loc.Kind == LLocal {
			return a, false
		}
		p := e.eval(in.Loc.Ptr).(Ptr)
		a.root = "H" + p.ID
		a.path = append(append([]any(nil), p.Path...), a.path...)
		return a, p.ID != ""
	}
	loc, write, has := in.access()
	if !has {
		return a, false
	}
	defer func() {
		if r := recover(); r != nil {
			if _, isRT := r.(runtimeError); isRT {
				ok = false
				return
			}
			panic(r)
		}
	}()
	e := env{s, g.stack[len(g.stack)-1]}
	for _, c := range in.Checks {
		if !e.eval(c.Cond).(bool) {
			return a, false
		}
	}
	a = access{g: g.id, in: m.shown(g, in), write: write, atomic: in.AtomicCall, header: loc.Header, isMap: loc.Map, path: e.path(loc.Path)}
	if loc.Kind == LGlobal {
		a.root = "G" + loc.Name
		return a, true
	}
	p := e.eval(loc.Ptr).(Ptr)
	if p.ID == "" {
		return a, false
	}
	a.root = "H" + p.ID
	if loc.Map {
		a.path = nil // a map is one piece of memory
	}
	a.path = append(append([]any(nil), p.Path...), a.path...)
	return a, true
}

// sliceAccess is what reading a whole slice, an append or a copy touches:
// an append with room writes the element after the slice's last; one
// without room reads the array to copy it; a copy writes its destination.
func (m *Machine) sliceAccess(s *State, g *goroutine, in *Instr) (access, bool) {
	e := env{s, g.stack[len(g.stack)-1]}
	sl := e.eval(in.X).(Rec)
	arr, off, n, c := sl.Vals[0].(Ptr), sl.Vals[1].(int), sl.Vals[2].(int), sl.Vals[3].(int)
	a := access{g: g.id, in: m.shown(g, in), root: "H" + arr.ID, path: append([]any(nil), arr.Path...)}
	switch in.Op {
	case OpSeg:
		return a, n > 0
	case OpCopy:
		a.write = true
		return a, min(n, len(e.source(in))) > 0
	}
	k := len(e.source(in))
	switch {
	case k == 0:
		return a, false
	case n+k <= c:
		a.write = true
		a.path = append(a.path, off+n)
		return a, true
	}
	return a, n > 0
}

func isPrefix(p, q []any) bool {
	if len(p) > len(q) {
		return false
	}
	for i := range p {
		if p[i] != q[i] {
			return false
		}
	}
	return true
}

// conflict reports whether two pending accesses are a data race: the same
// memory, at least one a write.
func conflict(a, b access) bool {
	if a.wg != "" || b.wg != "" {
		return a.root == b.root && a.wg != "" && b.wg != "" && a.wg != b.wg && len(a.path) == len(b.path) && isPrefix(a.path, b.path)
	}
	if a.root != b.root || (!a.write && !b.write) || (a.atomic && b.atomic) {
		return false
	}
	switch {
	case a.header:
		return isPrefix(b.path, a.path)
	case b.header:
		return isPrefix(a.path, b.path)
	}
	return isPrefix(a.path, b.path) || isPrefix(b.path, a.path)
}

// race finds two goroutines that are both about to touch the same memory,
// one of them writing. Both steps are enabled in the same state, so nothing
// orders them: that is a data race.
func (m *Machine) race(s *State) *Violation {
	ids := sortedKeys(s.gs)
	sort.Slice(ids, func(i, j int) bool { return idLess(ids[i], ids[j]) })
	var pending []access
	for _, id := range ids {
		if a, ok := m.pendingAccess(s, s.gs[id]); ok {
			pending = append(pending, a)
		}
	}
	for i, a := range pending {
		for _, b := range pending[i+1:] {
			if !conflict(a, b) {
				continue
			}
			if !a.write {
				a, b = b, a
			}
			verb := "reads"
			if b.write {
				verb = "writes"
			}
			what := ""
			if strings.HasPrefix(a.root, "G") {
				what = " on " + a.root[1:]
			} else if name, ok := m.P.HeapNames[a.root[1:]]; ok {
				what = " on " + name
			} else if a.isMap || b.isMap {
				what = " on a map"
			} else if n := len(a.path); n > 0 {
				if field, isField := a.path[n-1].(string); isField {
					what = " on field " + field
				}
			}
			if a.wg != "" {
				if a.wg != "add" {
					a, b = b, a
				}
				return &Violation{Kind: Race, Subject: " on a WaitGroup", Message: fmt.Sprintf("%s calls Add at %s:%d while %s is in Wait at %s:%d; an Add that starts from zero must happen before Wait",
					goroutineName(m.P, a.g), filepath.Base(a.in.Pos.Filename), a.in.Pos.Line,
					goroutineName(m.P, b.g), filepath.Base(b.in.Pos.Filename), b.in.Pos.Line),
					Blocked: []string{
						fmt.Sprintf("%s is about to run %s:%d  %s", goroutineName(m.P, a.g), filepath.Base(a.in.Pos.Filename), a.in.Pos.Line, a.in.Src),
						fmt.Sprintf("%s is about to run %s:%d  %s", goroutineName(m.P, b.g), filepath.Base(b.in.Pos.Filename), b.in.Pos.Line, b.in.Src),
					}}
			}
			return &Violation{Kind: Race, Message: fmt.Sprintf("%s writes at %s:%d while %s %s at %s:%d",
				goroutineName(m.P, a.g), filepath.Base(a.in.Pos.Filename), a.in.Pos.Line,
				goroutineName(m.P, b.g), verb, filepath.Base(b.in.Pos.Filename), b.in.Pos.Line),
				Subject: what,
				Blocked: []string{
					fmt.Sprintf("%s is about to run %s:%d  %s", goroutineName(m.P, a.g), filepath.Base(a.in.Pos.Filename), a.in.Pos.Line, a.in.Src),
					fmt.Sprintf("%s is about to run %s:%d  %s", goroutineName(m.P, b.g), filepath.Base(b.in.Pos.Filename), b.in.Pos.Line, b.in.Src),
				}}
		}
	}
	return nil
}

// panicText is how a panic value is shown.
func panicText(v Value) string {
	if r, ok := v.(Rec); ok && len(r.Keys) == 2 && r.Keys[0] == "type" {
		switch r.Vals[0] {
		case "":
			return "nil"
		case "string", "runtime.Error":
			return fmt.Sprint(showValue(r.Vals[1]))
		}
		return fmt.Sprintf("%v (%v)", showValue(r.Vals[1]), r.Vals[0])
	}
	return fmt.Sprint(v)
}

// showValue is a value as a message should print it: a string that the
// model holds as bytes is shown as text.
func showValue(v Value) any {
	if s, ok := v.(Seq); ok && len(s) > 0 {
		if text, isText := seqStr(v); isText {
			printable := true
			for i := 0; i < len(text); i++ {
				if text[i] < 9 || text[i] > 126 {
					printable = false
				}
			}
			if printable {
				return text
			}
		}
	}
	return v
}
