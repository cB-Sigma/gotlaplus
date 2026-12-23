package gosrc

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// TLA renders the program as a TLA+ module and its TLC configuration.
// init is the state the program starts in.
func (p *Program) TLA(init *State) (module, cfg string, err error) {
	em := &emitter{p: p, gname: map[string]string{}}
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(emitError); ok {
				err = e
				return
			}
			panic(r)
		}
	}()
	return em.module(init), em.config(), nil
}

type emitError string

func (e emitError) Error() string { return string(e) }

type emitter struct {
	p     *Program
	gname map[string]string
}

var reserved = map[string]bool{"heap": true, "chans": true, "routines": true, "vars": true, "Nil": true, "Get": true, "Put": true,
	"Deref": true, "Store": true, "PtrAt": true, "Stack": true, "Top": true, "At": true, "ReplaceTop": true, "SetTop": true, "Bump": true,
	"NewId": true, "Call": true, "Spawn": true, "Panic": true, "Before": true, "Init": true, "Next": true, "Run": true, "Return": true,
	"NewFrame": true, "Internal": true, "NoPanic": true, "Receives": true, "Sends": true, "Deliver": true, "GoDiv": true, "GoMod": true,
	"Quiescent": true, "Access": true, "Races": true, "NoAccess": true, "IsPrefix": true, "NoDataRace": true, "f": true, "g": true, "h": true, "c": true, "cur": true, "Len": true, "Head": true, "Tail": true, "Append": true,
	"SubSeq": true, "Seq": true, "LockerHeld": true, "LockerFree": true, "LockerSet": true, "l": true, "on": true, "Zeros": true, "Seg": true, "Overwrite": true, "vals": true, "src": true, "at": true, "z": true, "Digits": true, "SeqLess": true, "Gcd": true, "Rat": true, "RatAdd": true, "RatSub": true, "RatMul": true, "RatDiv": true, "RatLess": true, "sign": true, "div": true, "n": true, "NoValue": true, "Recoverers": true, "CanRecover": true, "EmptyMap": true, "MapHas": true, "MapGet": true, "MapLen": true, "MapKeys": true, "MapPut": true, "MapDel": true, "k": true, "j": true, "zero": true, "q": true, "i": true, "d": true, "s": true, "v": true, "a": true, "b": true, "p": true, "x": true, "hp": true,
	"path": true, "fn": true, "args": true, "label": true, "callee": true, "c1": true, "c2": true, "c3": true, "c4": true, "c5": true, "c6": true,
	"c7": true, "c8": true, "c9": true, "Spec": true, "Me": true, "Int": true, "Nat": true, "TRUE": true, "FALSE": true, "BOOLEAN": true, "STRING": true, "Cardinality": true}

func (em *emitter) global(name string) string {
	if n, ok := em.gname[name]; ok {
		return n
	}
	n := strings.ReplaceAll(name, ".", "_")
	if reserved[n] || strings.ToUpper(n) == n && len(n) > 1 {
		n += "_"
	}
	em.gname[name] = n
	return n
}

func fnIdent(name string) string {
	return moduleName(strings.NewReplacer(".", "_", "$", "_").Replace(name))
}

// shared is every variable except routines.
func (em *emitter) shared() []string {
	var out []string
	for _, g := range em.p.Globals {
		out = append(out, em.global(g.Name))
	}
	return append(out, "heap", "chans")
}

func (em *emitter) unchanged(changed ...string) string {
	var rest []string
	for _, v := range em.shared() {
		keep := true
		for _, c := range changed {
			if c == v {
				keep = false
			}
		}
		if keep {
			rest = append(rest, v)
		}
	}
	if len(rest) == 0 {
		return ""
	}
	return "UNCHANGED <<" + strings.Join(rest, ", ") + ">>"
}

// ---- values and expressions ----

func tlaID(id string) string {
	if id == "" {
		return "<<>>"
	}
	return "<<" + strings.ReplaceAll(id, ".", ", ") + ">>"
}

func tlaString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`).Replace(s) + `"`
}

// tlaStr is a Go string constant: its bytes, with the text in a comment.
func tlaStr(s string) string {
	parts := make([]string, len(s))
	for i := 0; i < len(s); i++ {
		parts[i] = strconv.Itoa(int(s[i]))
	}
	text := strings.NewReplacer("*)", "* )", "(*", "( *", "\n", " ", "\r", " ").Replace(s)
	return "<<" + strings.Join(parts, ", ") + ">> (* " + strconv.Quote(text) + " *)"
}

func tlaValue(v Value) string {
	switch v := v.(type) {
	case int:
		if v < 0 {
			return "(" + strconv.Itoa(v) + ")"
		}
		return strconv.Itoa(v)
	case bool:
		if v {
			return "TRUE"
		}
		return "FALSE"
	case string:
		return tlaString(v)
	case Seq:
		parts := make([]string, len(v))
		for i, e := range v {
			parts[i] = tlaValue(e)
		}
		return "<<" + strings.Join(parts, ", ") + ">>"
	case Rec:
		if len(v.Keys) == 0 {
			return "<<>>"
		}
		parts := make([]string, len(v.Keys))
		for i, k := range v.Keys {
			parts[i] = k + " |-> " + tlaValue(v.Vals[i])
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case Ptr:
		if v.ID == "" {
			return "Nil"
		}
		path := make([]string, len(v.Path))
		for i, el := range v.Path {
			switch el := el.(type) {
			case string:
				path[i] = tlaString(el)
			case int:
				path[i] = strconv.Itoa(el + 1)
			}
		}
		return "[id |-> " + tlaID(v.ID) + ", path |-> <<" + strings.Join(path, ", ") + ">>]"
	case MapVal:
		parts := make([]string, 0, len(v.Keys)+1)
		for i, k := range v.Keys {
			parts = append(parts, "("+tlaValue(k)+" :> "+tlaValue(v.Vals[i])+")")
		}
		return strings.Join(append(parts, "EmptyMap"), " @@ ")
	case SetVal:
		parts := make([]string, len(v))
		for i, e := range v {
			parts[i] = tlaValue(e)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case Chan:
		return tlaID(v.ID)
	case GID:
		return tlaID(string(v))
	case globalRef:
		panic(emitError("internal: a reference to a package-level variable escaped"))
	}
	panic(fmt.Sprintf("gosrc: no TLA+ form for %T", v))
}

// suffix renders a path as record and sequence selectors: .f[(i) + 1]
func (em *emitter) suffix(path []PathElem, fr string) string {
	var b strings.Builder
	for _, el := range path {
		if el.Field != "" {
			b.WriteString("." + el.Field)
		} else {
			b.WriteString("[" + em.index(el.Index, fr) + "]")
		}
	}
	return b.String()
}

// index is a Go index as a TLA+ one, which counts from 1.
func (em *emitter) index(i Expr, fr string) string {
	if c, ok := i.(Const); ok {
		return strconv.Itoa(c.V.(int) + 1)
	}
	return em.x(i, fr) + " + 1"
}

func (em *emitter) pathSeq(path []PathElem, fr string) string {
	parts := make([]string, len(path))
	for i, el := range path {
		if el.Field != "" {
			parts[i] = tlaString(el.Field)
		} else {
			parts[i] = em.index(el.Index, fr)
		}
	}
	return "<<" + strings.Join(parts, ", ") + ">>"
}

func (em *emitter) ptr(l *Loc, fr string) string {
	p := em.x(l.Ptr, fr)
	if len(l.Path) == 0 {
		return p
	}
	return "PtrAt(" + p + ", " + em.pathSeq(l.Path, fr) + ")"
}

func (em *emitter) read(l *Loc, fr string) string {
	if l.Map {
		p, first := em.x(l.Ptr, fr), l.Path[0]
		switch {
		case first.Pseudo == "len":
			return "MapLen(" + p + ")"
		case first.Pseudo == "keys":
			return "MapKeys(" + p + ")"
		}
		return "MapGet(" + p + ", " + em.x(first.Key, fr) + ", " + tlaValue(first.Zero) + ")" + em.suffix(l.Path[1:], fr)
	}
	switch l.Kind {
	case LGlobal:
		return em.global(l.Name) + em.suffix(l.Path, fr)
	case LLocal:
		return fr + "." + l.Name + em.suffix(l.Path, fr)
	}
	return "Deref(" + em.ptr(l, fr) + ")"
}

// x renders a pure expression. fr is the TLA+ expression for the frame
// whose locals it reads.
func (em *emitter) x(e Expr, fr string) string {
	switch e := e.(type) {
	case Const:
		return tlaValue(e.V)
	case StrLit:
		return tlaStr(e.S)
	case Local:
		return fr + "." + e.Name
	case Bin:
		a, b := em.x(e.X, fr), em.x(e.Y, fr)
		switch e.Op {
		case "f+":
			return "RatAdd(" + a + ", " + b + ")"
		case "f-":
			return "RatSub(" + a + ", " + b + ")"
		case "f*":
			return "RatMul(" + a + ", " + b + ")"
		case "f/":
			return "RatDiv(" + a + ", " + b + ")"
		case "f<":
			return "RatLess(" + a + ", " + b + ")"
		case "f<=":
			return "~RatLess(" + b + ", " + a + ")"
		case "f>":
			return "RatLess(" + b + ", " + a + ")"
		case "f>=":
			return "~RatLess(" + a + ", " + b + ")"
		case "s<":
			return "SeqLess(" + a + ", " + b + ")"
		case "s<=":
			return "~SeqLess(" + b + ", " + a + ")"
		case "s>":
			return "SeqLess(" + b + ", " + a + ")"
		case "s>=":
			return "~SeqLess(" + a + ", " + b + ")"
		case "/":
			return "GoDiv(" + a + ", " + b + ")"
		case "%":
			return "GoMod(" + a + ", " + b + ")"
		}
		op := map[string]string{"+": "+", "-": "-", "*": "*", "==": "=", "!=": "#", "<": "<", "<=": "<=", ">": ">", ">=": ">=",
			"&&": "/\\", "||": "\\/", "++": "\\o"}[e.Op]
		return "(" + a + " " + op + " " + b + ")"
	case Un:
		if e.Op == "!" {
			return "~" + em.x(e.X, fr)
		}
		return "(0 - " + em.x(e.X, fr) + ")"
	case Field:
		return em.x(e.X, fr) + "." + e.Name
	case Index:
		return em.x(e.X, fr) + "[" + em.index(e.I, fr) + "]"
	case Len:
		return "Len(" + em.x(e.X, fr) + ")"
	case Append:
		parts := make([]string, len(e.Elems))
		for i, el := range e.Elems {
			parts[i] = em.x(el, fr)
		}
		if len(parts) == 1 {
			return "Append(" + em.x(e.X, fr) + ", " + parts[0] + ")"
		}
		return "(" + em.x(e.X, fr) + " \\o <<" + strings.Join(parts, ", ") + ">>)"
	case Concat:
		return "(" + em.x(e.X, fr) + " \\o " + em.x(e.Y, fr) + ")"
	case Slice:
		x := em.x(e.X, fr)
		lo, hi := "1", "Len("+x+")"
		if e.Lo != nil {
			lo = em.index(e.Lo, fr)
		}
		if e.Hi != nil {
			hi = em.x(e.Hi, fr)
		}
		return "SubSeq(" + x + ", " + lo + ", " + hi + ")"
	case MkRec:
		if len(e.Keys) == 0 {
			return "<<>>"
		}
		parts := make([]string, len(e.Keys))
		for i, k := range e.Keys {
			parts[i] = k + " |-> " + em.x(e.Vals[i], fr)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case MkSeq:
		parts := make([]string, len(e.Elems))
		for i, el := range e.Elems {
			parts[i] = em.x(el, fr)
		}
		return "<<" + strings.Join(parts, ", ") + ">>"
	case Repeat:
		return "Zeros(" + em.x(e.N, fr) + ", " + em.x(e.V, fr) + ")"
	case With:
		return "[" + em.x(e.X, fr) + " EXCEPT !" + em.suffix(e.Path, fr) + " = " + em.x(e.V, fr) + "]"
	case PtrAdd:
		return "PtrAt(" + em.x(e.X, fr) + ", " + em.pathSeq(e.Path, fr) + ")"
	case Sprintf:
		if e.Kinds == nil {
			return tlaString(e.Format)
		}
		pieces, _ := formatPieces(e.Format)
		var parts []string
		n := 0
		for _, p := range pieces {
			if p.verb == 0 {
				parts = append(parts, tlaStr(p.text))
				continue
			}
			a := em.x(e.Args[n], fr)
			switch e.Kinds[n] {
			case 'i':
				parts = append(parts, "Digits("+a+")")
			case 'b':
				parts = append(parts, "(IF "+a+" THEN "+tlaStr("true")+" ELSE "+tlaStr("false")+")")
			default:
				if p.verb == 'q' {
					parts = append(parts, "<<34>>", a, "<<34>>")
				} else {
					parts = append(parts, a)
				}
			}
			n++
		}
		if len(parts) == 0 {
			return "<<>>"
		}
		return "(" + strings.Join(parts, " \\o ") + ")"
	case Cond:
		return "(IF " + em.x(e.C, fr) + " THEN " + em.x(e.A, fr) + " ELSE " + em.x(e.B, fr) + ")"
	case Read:
		return em.read(e.Loc, fr)
	case MkMap:
		parts := make([]string, 0, len(e.Keys)+1)
		for i := range e.Keys {
			parts = append(parts, "("+em.x(e.Keys[i], fr)+" :> "+em.x(e.Vals[i], fr)+")")
		}
		return "(" + strings.Join(append(parts, "EmptyMap"), " @@ ") + ")"
	case SetEmpty:
		return "(" + em.x(e.X, fr) + " = {})"
	case SetWithout:
		return "(" + em.x(e.X, fr) + " \\ {" + em.x(e.E, fr) + "})"
	}
	panic(fmt.Sprintf("gosrc: no TLA+ form for %T", e))
}

// ---- layout helpers ----

func indent(s string, n int) string {
	pad := strings.Repeat(" ", n)
	return strings.ReplaceAll(s, "\n", "\n"+pad)
}

// junction lays items out as a TLA+ conjunction or disjunction list.
func junction(op string, items ...string) string {
	var kept []string
	for _, it := range items {
		if it != "" {
			kept = append(kept, it)
		}
	}
	if len(kept) == 1 {
		return kept[0]
	}
	for i, it := range kept {
		kept[i] = op + " " + indent(it, 3)
	}
	return strings.Join(kept, "\n")
}

func conj(items ...string) string { return junction("/\\", items...) }
func disj(items ...string) string { return junction("\\/", items...) }

// frame is the current frame with its pc moved and some locals changed.
func frameWith(pc string, upd ...string) string {
	parts := []string{"!.pc = " + pc}
	for _, u := range upd {
		if u != "" {
			parts = append(parts, u)
		}
	}
	return "[f EXCEPT " + strings.Join(parts, ", ") + "]"
}

func (em *emitter) label(f *Func, i int) string {
	if i < 0 || i >= len(f.Instrs) {
		return `"return"`
	}
	return `"` + f.Instrs[i].Label + `"`
}

func (em *emitter) frameCall(fn string, args []string) string {
	name := "Frame_" + fnIdent(fn)
	if len(args) == 0 {
		return name
	}
	return name + "(" + strings.Join(args, ", ") + ")"
}

// source is what an append or a copy takes its values from.
func (em *emitter) source(in *Instr) string {
	return em.sourceIn(in, "f")
}

func (em *emitter) sourceIn(in *Instr, fr string) string {
	switch in.Fn {
	case "slice":
		return "Seg(" + em.x(in.Y, fr) + ")"
	case "seq":
		return em.x(in.Y, fr)
	}
	parts := make([]string, len(in.Args))
	for i, a := range in.Args {
		parts[i] = em.x(a, fr)
	}
	return "<<" + strings.Join(parts, ", ") + ">>"
}

// callee is the frame an instruction's call starts in.
func (em *emitter) callee(in *Instr) string {
	if in.Fn != "" {
		return em.frameCall(in.Fn, em.args(in.Args))
	}
	fv := em.x(in.X, "f")
	return "NewFrame(" + fv + ".fn, " + fv + ".env \\o <<" + strings.Join(em.args(in.Args), ", ") + ">>)"
}

func (em *emitter) args(xs []Expr) []string {
	out := make([]string, len(xs))
	for i, a := range xs {
		out[i] = em.x(a, "f")
	}
	return out
}

// write renders an assignment to a location: either a change to the frame
// (upd) or a conjunct on a shared variable (set), which names what changed.
func (em *emitter) write(l *Loc, val string) (upd, set, changed string) {
	if l.Map {
		if len(l.Path) != 1 {
			panic(emitError("internal: assignment inside a map entry"))
		}
		return "", "heap' = MapPut(heap, " + em.x(l.Ptr, "f") + ", " + em.x(l.Path[0].Key, "f") + ", " + val + ")", "heap"
	}
	switch l.Kind {
	case LLocal:
		return "!." + l.Name + em.suffix(l.Path, "f") + " = " + val, "", ""
	case LGlobal:
		g := em.global(l.Name)
		if len(l.Path) == 0 {
			return "", g + "' = " + val, g
		}
		return "", g + "' = [" + g + " EXCEPT !" + em.suffix(l.Path, "f") + " = " + val + "]", g
	}
	return "", "heap' = Store(heap, " + em.ptr(l, "f") + ", " + val + ")", "heap"
}

// step is the common shape: move to next, change the frame, change at most
// one shared variable.
func (em *emitter) step(next string, l *Loc, val string, extraUpd ...string) string {
	if l == nil {
		return conj("routines' = SetTop(g, "+frameWith(next, extraUpd...)+")", em.unchanged())
	}
	upd, set, changed := em.write(l, val)
	return conj("routines' = SetTop(g, "+frameWith(next, append(extraUpd, upd)...)+")", set, em.unchanged(changed))
}

// panics is a goroutine panicking with a runtime message.
func (em *emitter) panics(msg string) string {
	return "Panic(g, [type |-> \"runtime.Error\", val |-> " + tlaString(msg) + "])"
}

// ---- instructions ----

func (em *emitter) instr(f *Func, in *Instr) string {
	next := em.label(f, in.Next)
	var body string
	switch in.Op {
	case OpAssign:
		body = em.step(next, nil, "", "!."+in.Dst+" = "+em.x(in.X, "f"))
	case OpLoad:
		var upd []string
		if in.Dst != "" {
			upd = append(upd, "!."+in.Dst+" = "+em.read(in.Loc, "f"))
		}
		if in.Ok != "" {
			upd = append(upd, "!."+in.Ok+" = MapHas("+em.x(in.Loc.Ptr, "f")+", "+em.x(in.Loc.Path[0].Key, "f")+")")
		}
		body = em.step(next, nil, "", upd...)
	case OpArm:
		c := em.x(in.X, "f")
		body = conj("routines' = SetTop(g, "+frameWith(next, "!."+in.Dst+" = (chans["+c+"].mode > 0)")+")",
			"chans' = [chans EXCEPT !["+c+"].mode = "+fmt.Sprint(map[string]int{"timer": 1}[in.Fn])+"]", em.unchanged("chans"))
	case OpChanLen:
		c := em.x(in.X, "f")
		val := "Len(chans[" + c + "].buf)"
		if in.Fn == "cap" {
			val = "chans[" + c + "].cap"
		}
		body = em.step(next, nil, "", "!."+in.Dst+" = IF "+c+" = <<>> THEN 0 ELSE "+val)
	case OpSeg:
		body = em.step(next, nil, "", "!."+in.Dst+" = Seg("+em.x(in.X, "f")+")")
	case OpAppend:
		grown := "[arr |-> [id |-> NewId(g), path |-> <<>>], off |-> 0, len |-> s.len + Len(vals), cap |-> c]"
		body = "LET s == " + em.x(in.X, "f") + "\n    vals == " + em.source(in) + "\nIN IF s.len + Len(vals) <= s.cap\n   THEN " + indent(conj(
			"routines' = SetTop(g, "+frameWith(next, "!."+in.Dst+" = [s EXCEPT !.len = @ + Len(vals)]")+")",
			"heap' = IF Len(vals) = 0 THEN heap ELSE Store(heap, s.arr, Overwrite(Deref(s.arr), s.off + s.len, vals))",
			em.unchanged("heap")), 8) + "\n   ELSE LET c == IF 2 * s.cap > s.len + Len(vals) THEN 2 * s.cap ELSE s.len + Len(vals) IN\n        " + indent(conj(
			"routines' = Bump(g, "+frameWith(next, "!."+in.Dst+" = "+grown)+")",
			"heap' = (NewId(g) :> (Seg(s) \\o vals \\o Zeros(c - s.len - Len(vals), "+tlaValue(in.Zero)+"))) @@ heap",
			em.unchanged("heap")), 8)
	case OpCopy:
		body = "LET d == " + em.x(in.X, "f") + "\n    src == " + em.source(in) + "\n    k == IF d.len < Len(src) THEN d.len ELSE Len(src)\nIN " + indent(conj(
			"routines' = SetTop(g, "+frameWith(next, "!."+in.Dst+" = k")+")",
			"heap' = IF k = 0 THEN heap ELSE Store(heap, d.arr, Overwrite(Deref(d.arr), d.off, SubSeq(src, 1, k)))",
			em.unchanged("heap")), 3)
	case OpDelete:
		body = conj("routines' = SetTop(g, "+frameWith(next)+")",
			"heap' = MapDel(heap, "+em.x(in.Loc.Ptr, "f")+", "+em.x(in.Loc.Path[0].Key, "f")+")", em.unchanged("heap"))
	case OpChooseFrom:
		body = "\\E k \\in " + em.x(in.X, "f") + " :\n   " + indent(em.step(next, nil, "", "!."+in.Dst+" = k"), 3)
	case OpStore:
		body = em.step(next, in.Loc, em.x(in.X, "f"))
	case OpIf:
		body = em.step("IF "+em.x(in.X, "f")+" THEN "+next+" ELSE "+em.label(f, in.Else), nil, "")
	case OpCall:
		body = conj("routines' = Call(g, "+frameWith(next)+", "+em.callee(in)+")", em.unchanged())
	case OpResults:
		var upd []string
		for i, r := range in.Rets {
			upd = append(upd, fmt.Sprintf("!.%s = routines[g].ret[%d]", r, i+1))
		}
		body = conj("routines' = [routines EXCEPT ![g].stack = ReplaceTop(g, "+frameWith(next, upd...)+"), ![g].ret = <<>>]", em.unchanged())
	case OpRet:
		body = em.step(`"return"`, nil, "", "!.ret = <<"+strings.Join(em.args(in.Args), ", ")+">>")
	case OpGo:
		body = conj("routines' = Spawn(g, "+frameWith(next)+", "+em.callee(in)+")", em.unchanged())
	case OpDefer:
		d := "[fn |-> " + tlaString(in.Fn) + ", args |-> <<" + strings.Join(em.args(in.Args), ", ") + ">>]"
		if in.Fn == "" {
			fv := em.x(in.X, "f")
			d = "[fn |-> " + fv + ".fn, args |-> " + fv + ".env \\o <<" + strings.Join(em.args(in.Args), ", ") + ">>]"
		}
		body = em.step(next, nil, "", "!.defers = Append(@, "+d+")")
	case OpNew:
		body = conj("routines' = Bump(g, "+frameWith(next, "!."+in.Dst+" = [id |-> NewId(g), path |-> <<>>]")+")",
			"heap' = (NewId(g) :> "+em.x(in.X, "f")+") @@ heap", em.unchanged("heap"))
	case OpMakeChan:
		body = conj("routines' = Bump(g, "+frameWith(next, "!."+in.Dst+" = NewId(g)")+")",
			"chans' = (NewId(g) :> [cap |-> "+em.x(in.X, "f")+", buf |-> <<>>, closed |-> FALSE, mode |-> "+fmt.Sprint(map[string]int{"timer": 1, "ticker": 2}[in.Fn])+"]) @@ chans", em.unchanged("chans"))
	case OpPanic:
		body = "Panic(g, " + em.x(in.X, "f") + ")"
	case OpRecover:
		body = conj("routines' = [routines EXCEPT ![g].stack = ReplaceTop(g, "+frameWith(next, "!."+in.Dst+" = routines[g].pan")+"), ![g].pan = NoValue]", em.unchanged())
	case OpExit:
		body = conj("routines' = IF Len(Stack(g)) = 1\n             THEN [h \\in DOMAIN routines \\ {g} |-> routines[h]]\n             ELSE [routines EXCEPT ![g].stack = SubSeq(Stack(g), 1, Len(Stack(g)) - 1), ![g].ret = <<"+strings.Join(em.args(in.Args), ", ")+">>]", em.unchanged())
	case OpChoose:
		body = "\\E i \\in 0..(" + em.x(in.X, "f") + " - 1) :\n   " + indent(em.step(next, nil, "", "!."+in.Dst+" = i"), 3)
	case OpPick:
		var alts []string
		for _, a := range in.Alts {
			args := make([]string, len(a.Args))
			for i, v := range a.Args {
				args[i] = tlaValue(v)
			}
			alts = append(alts, "routines' = Call(g, f, "+em.frameCall(a.Fn, args)+")   \\* "+altString(a))
		}
		body = conj(disj(alts...), em.unchanged())
	case OpClose:
		c := em.x(in.X, "f")
		body = "LET c == " + c + " IN\nIF c = <<>> THEN " + em.panics("close of nil channel") + "\nELSE IF chans[c].closed THEN " + em.panics("close of closed channel") +
			"\nELSE " + indent(conj("routines' = SetTop(g, "+frameWith(next)+")",
			"chans' = [chans EXCEPT ![c].closed = TRUE]", em.unchanged("chans")), 5)
	case OpSelect:
		body = em.selectBody(f, in)
	default:
		body = em.syncBody(f, in, next)
	}
	// The first check that fails decides the panic.
	for i := len(in.Checks) - 1; i >= 0; i-- {
		c := in.Checks[i]
		body = "IF " + em.x(c.Cond, "f") + "\nTHEN " + indent(body, 5) + "\nELSE " + em.panics("runtime error: "+c.Msg)
	}
	var b strings.Builder
	if in.Pos.Line > 0 {
		fmt.Fprintf(&b, "\\* %s:%d   %s\n", filepath.Base(in.Pos.Filename), in.Pos.Line, in.Src)
	}
	fmt.Fprintf(&b, "%s(g) ==\n    /\\ At(g, \"%s\")\n    /\\ LET f == Top(g) IN\n       %s\n", in.Label, in.Label, indent(body, 7))
	return b.String()
}

func (em *emitter) syncBody(f *Func, in *Instr, next string) string {
	cur := em.read(in.Loc, "f")
	let := "LET cur == " + cur + " IN\n"
	set := func(val string) string { return em.step(next, in.Loc, val) }
	stay := em.step(next, nil, "")
	ite := func(cond, then, msg string) string {
		return let + "IF " + cond + "\nTHEN " + indent(then, 5) + "\nELSE " + em.panics("sync: "+msg)
	}
	switch in.Op {
	case OpLock:
		if in.RW {
			return let + conj("~cur.w /\\ cur.r = 0", set("[cur EXCEPT !.w = TRUE, !.want = @ - 1]"))
		}
		return conj(cur+" = FALSE", set("TRUE"))
	case OpUnlock:
		if in.RW {
			return ite("cur.w", set("[cur EXCEPT !.w = FALSE]"), "Unlock of unlocked RWMutex")
		}
		return ite("cur", set("FALSE"), "unlock of unlocked mutex")
	case OpWLockWant:
		return let + set("[cur EXCEPT !.want = @ + 1]")
	case OpRLock:
		return let + conj("~cur.w /\\ cur.want = 0", set("[cur EXCEPT !.r = @ + 1]"))
	case OpRUnlock:
		return ite("cur.r > 0", set("[cur EXCEPT !.r = @ - 1]"), "RUnlock of unlocked RWMutex")
	case OpWgAdd:
		n := em.x(in.X, "f")
		return ite("cur + "+n+" >= 0", set("cur + "+n), "negative WaitGroup counter")
	case OpWgWait:
		return conj(cur+" = 0", stay)
	case OpOnceEnter:
		return let + conj("cur # 1", "IF cur = 0\nTHEN "+indent(em.step(next, in.Loc, "1", "!."+in.Dst+" = TRUE"), 5)+
			"\nELSE "+indent(em.step(next, nil, "", "!."+in.Dst+" = FALSE"), 5))
	case OpOnceLeave:
		return set("2")
	}
	// Condition variables live on the heap.
	if in.Loc.Kind != LPtr {
		panic(emitError(fmt.Sprintf("%s:%d: cannot translate a sync.Cond that is not used through a pointer (create it with sync.NewCond)", filepath.Base(in.Pos.Filename), in.Pos.Line)))
	}
	cp := em.ptr(in.Loc, "f")
	move := "routines' = SetTop(g, " + frameWith(next) + ")"
	switch in.Op {
	case OpCondWait1:
		return ite("LockerHeld(cur.L)", conj(move,
			"heap' = Store(LockerSet(heap, cur.L, FALSE), "+cp+", [cur EXCEPT !.waiters = Append(@, g)])", em.unchanged("heap")), "unlock of unlocked mutex")
	case OpCondWait2:
		return let + conj("\\A i \\in 1..Len(cur.waiters) : cur.waiters[i] # g", "LockerFree(cur.L)", move,
			"heap' = LockerSet(heap, cur.L, TRUE)", em.unchanged("heap"))
	case OpSignal:
		return let + "IF cur.waiters = <<>>\nTHEN " + indent(stay, 5) + "\nELSE " + indent("\\E i \\in 1..Len(cur.waiters) :\n   "+indent(conj(move,
			"heap' = Store(heap, "+cp+", [cur EXCEPT !.waiters = SubSeq(@, 1, i - 1) \\o SubSeq(@, i + 1, Len(@))])", em.unchanged("heap")), 3), 5)
	case OpBroadcast:
		return let + conj(move, "heap' = Store(heap, "+cp+", [cur EXCEPT !.waiters = <<>>])", em.unchanged("heap"))
	}
	panic(fmt.Sprintf("gosrc: op %d has no TLA+ form", in.Op))
}

func (em *emitter) selectBody(f *Func, in *Instr) string {
	var cases, ready []string
	for i, c := range in.Cases {
		next := em.label(f, c.Next)
		move := "routines' = SetTop(g, " + frameWith(next) + ")"
		if c.Timeout {
			cases = append(cases, "\\* the timeout fires\n"+conj(move, em.unchanged()))
			ready = append(ready, "TRUE")
			continue
		}
		ch := em.x(c.Ch, "f")
		name := fmt.Sprintf("c%d", i+1)
		let := "LET " + name + " == " + ch + " IN\n"
		if c.Send {
			v := em.x(c.Val, "f")
			body := conj(name+" # <<>>", "IF chans["+name+"].closed\nTHEN "+em.panics("send on closed channel")+"\nELSE "+indent(disj(
				conj("Len(chans["+name+"].buf) < chans["+name+"].cap", move, "chans' = [chans EXCEPT !["+name+"].buf = Append(@, "+v+")]", em.unchanged("chans")),
				conj("chans["+name+"].cap = 0", "\\E h \\in DOMAIN routines \\ {g} :\n   "+indent(conj("Receives(h, "+name+")",
					"routines' = [routines EXCEPT ![g].stack = ReplaceTop(g, "+frameWith(next)+"),\n                             ![h].stack = ReplaceTop(h, Deliver(h, "+name+", "+v+"))]"), 3), em.unchanged()),
			), 5))
			cases = append(cases, "\\* send\n"+let+body)
			ready = append(ready, "("+ch+" # <<>> /\\ (chans["+ch+"].closed \\/ Len(chans["+ch+"].buf) < chans["+ch+"].cap \\/ (chans["+ch+"].cap = 0 /\\ \\E h \\in DOMAIN routines \\ {g} : Receives(h, "+ch+"))))")
			continue
		}
		got := func(val, ok string) string {
			var upd []string
			if c.Dst != "" {
				upd = append(upd, "!."+c.Dst+" = "+val)
			}
			if c.Ok != "" {
				upd = append(upd, "!."+c.Ok+" = "+ok)
			}
			return "routines' = SetTop(g, " + frameWith(next, upd...) + ")"
		}
		body := conj(name+" # <<>>", disj(
			"\\* a timer or a ticker can fire at any moment\n"+conj("chans["+name+"].mode > 0 /\\ Len(chans["+name+"].buf) = 0", got(tlaValue(c.Zero), "TRUE"),
				"chans' = IF chans["+name+"].mode = 1 THEN [chans EXCEPT !["+name+"].mode = 0] ELSE chans", em.unchanged("chans")),
			conj("Len(chans["+name+"].buf) > 0", got("Head(chans["+name+"].buf)", "TRUE"), "chans' = [chans EXCEPT !["+name+"].buf = Tail(@)]", em.unchanged("chans")),
			conj("Len(chans["+name+"].buf) = 0 /\\ chans["+name+"].closed", got(tlaValue(c.Zero), "FALSE"), em.unchanged()),
		))
		cases = append(cases, "\\* receive\n"+let+body)
		ready = append(ready, "("+ch+" # <<>> /\\ (chans["+ch+"].mode > 0 \\/ Len(chans["+ch+"].buf) > 0 \\/ chans["+ch+"].closed \\/ (chans["+ch+"].cap = 0 /\\ \\E h \\in DOMAIN routines \\ {g} : Sends(h, "+ch+"))))")
	}
	if in.Else >= 0 {
		var none []string
		for _, r := range ready {
			none = append(none, "~"+r)
		}
		cases = append(cases, "\\* default: nothing else is ready\n"+conj(append(none, "routines' = SetTop(g, "+frameWith(em.label(f, in.Else))+")", em.unchanged())...))
	}
	if len(cases) == 0 {
		return "FALSE   \\* an empty select blocks for ever"
	}
	return disj(cases...)
}

// channelTables defines where goroutines wait to receive or send, for the
// unbuffered hand-off.
func (em *emitter) channelTables() string {
	var recv, deliver, send []string
	for _, name := range em.p.Order {
		f := em.p.Funcs[name]
		for _, in := range f.Instrs {
			if in.Op != OpSelect {
				continue
			}
			for _, c := range in.Cases {
				if c.Timeout {
					continue
				}
				at := "(At(h, \"" + in.Label + "\") /\\ " + em.x(c.Ch, "Top(h)") + " = c)"
				if c.Send {
					send = append(send, at)
					continue
				}
				upd := []string{"!.pc = " + em.label(f, c.Next)}
				if c.Dst != "" {
					upd = append(upd, "!."+c.Dst+" = v")
				}
				if c.Ok != "" {
					upd = append(upd, "!."+c.Ok+" = TRUE")
				}
				recv = append(recv, at)
				deliver = append(deliver, at+" -> [Top(h) EXCEPT "+strings.Join(upd, ", ")+"]")
			}
		}
	}
	var b strings.Builder
	b.WriteString("\\* Receives(h, c): goroutine h is waiting to receive from channel c.\n")
	if len(recv) == 0 {
		b.WriteString("Receives(h, c) == FALSE\nDeliver(h, c, v) == Top(h)\n")
	} else {
		b.WriteString("Receives(h, c) ==\n    " + indent(disj(recv...), 4) + "\n")
		b.WriteString("\\* Deliver(h, c, v): h's frame once it has received v from c.\n")
		b.WriteString("Deliver(h, c, v) ==\n    CASE " + strings.Join(deliver, "\n      [] ") + "\n")
	}
	b.WriteString("\\* Sends(h, c): goroutine h is waiting to send on channel c.\n")
	if len(send) == 0 {
		b.WriteString("Sends(h, c) == FALSE\n")
	} else {
		b.WriteString("Sends(h, c) ==\n    " + indent(disj(send...), 4) + "\n")
	}
	return b.String()
}

// accessTable defines what each goroutine is about to read or write, for
// the data race check.
func (em *emitter) accessTable() string {
	var rows []string
	for _, name := range em.p.Order {
		f := em.p.Funcs[name]
		if f == nil || name == "$init" {
			continue
		}
		for _, in := range f.Instrs {
			if in.Op == OpSeg || in.Op == OpAppend || in.Op == OpCopy {
				sl := em.x(in.X, "Top(g)")
				at := "At(g, \"" + in.Label + "\")"
				whole := func(write string) string {
					return "[w |-> " + write + ", hdr |-> FALSE, atom |-> FALSE, wg |-> \"\", glob |-> \"\", id |-> " + sl + ".arr.id, path |-> " + sl + ".arr.path]"
				}
				switch in.Op {
				case OpSeg:
					rows = append(rows, at+" /\\ "+sl+".len > 0 ->\n           "+whole("FALSE"))
				case OpCopy:
					rows = append(rows, at+" /\\ "+sl+".len > 0 /\\ Len("+em.sourceIn(in, "Top(g)")+") > 0 ->\n           "+whole("TRUE"))
				default:
					vals := em.sourceIn(in, "Top(g)")
					rows = append(rows, at+" /\\ Len("+vals+") > 0 /\\ "+sl+".len + Len("+vals+") <= "+sl+".cap ->\n           [w |-> TRUE, hdr |-> FALSE, atom |-> FALSE, wg |-> \"\", glob |-> \"\", id |-> "+sl+".arr.id, path |-> "+sl+".arr.path \\o <<"+sl+".off + "+sl+".len + 1>>]")
					rows = append(rows, at+" /\\ Len("+vals+") > 0 /\\ "+sl+".len > 0 ->\n           "+whole("FALSE"))
				}
				continue
			}
			if !in.Atomic && (in.Op == OpWgWait || in.Op == OpWgAdd) && in.Loc.Kind != LLocal {
				fr := "Top(g)"
				cond := "At(g, \"" + in.Label + "\")"
				kind, w := "wait", "FALSE"
				if in.Op == OpWgAdd {
					kind, w = "add", "TRUE"
					cond += " /\\ " + em.read(in.Loc, fr) + " = 0 /\\ " + em.x(in.X, fr) + " > 0"
				}
				var where string
				if in.Loc.Kind == LGlobal {
					where = "glob |-> " + tlaString(in.Loc.Name) + ", id |-> <<>>, path |-> " + em.pathSeq(in.Loc.Path, fr)
				} else {
					p := em.x(in.Loc.Ptr, fr)
					path := p + ".path"
					if len(in.Loc.Path) > 0 {
						path += " \\o " + em.pathSeq(in.Loc.Path, fr)
					}
					where = "glob |-> \"\", id |-> " + p + ".id, path |-> " + path
				}
				rows = append(rows, fmt.Sprintf("%s ->\n           [w |-> %s, hdr |-> FALSE, atom |-> FALSE, wg |-> %s, %s]", cond, w, tlaString(kind), where))
				continue
			}
			loc, write, ok := in.access()
			if !ok {
				continue
			}
			fr := "Top(g)"
			cond := "At(g, \"" + in.Label + "\")"
			for _, c := range in.Checks {
				cond += " /\\ " + em.x(c.Cond, fr)
			}
			var where string
			if loc.Kind == LGlobal {
				where = "glob |-> " + tlaString(loc.Name) + ", id |-> <<>>, path |-> " + em.pathSeq(loc.Path, fr)
			} else {
				p := em.x(loc.Ptr, fr)
				path := p + ".path"
				if len(loc.Path) > 0 && !loc.Map {
					path += " \\o " + em.pathSeq(loc.Path, fr)
				}
				where = "glob |-> \"\", id |-> " + p + ".id, path |-> " + path
			}
			rows = append(rows, fmt.Sprintf("%s ->\n           [w |-> %s, hdr |-> %s, atom |-> %s, wg |-> \"\", %s]", cond, tlaValue(write), tlaValue(loc.Header), tlaValue(in.AtomicCall && in.Loc != nil), where))
		}
	}
	var b strings.Builder
	b.WriteString(`\* ---- data races ----

\* Access(g): the shared memory goroutine g is about to read or write.
NoAccess == [w |-> FALSE, hdr |-> FALSE, atom |-> FALSE, wg |-> "", glob |-> "", id |-> <<>>, path |-> <<>>]
`)
	if len(rows) == 0 {
		b.WriteString("Access(g) == NoAccess\n")
	} else {
		b.WriteString("Access(g) ==\n    CASE " + strings.Join(rows, "\n      [] ") + "\n      [] OTHER -> NoAccess\n")
	}
	b.WriteString(`IsPrefix(p, q) == Len(p) <= Len(q) /\ SubSeq(q, 1, Len(p)) = p
\* Two accesses race when they touch the same memory and one is a write.
\* Reading a slice's length (hdr) does not touch its elements.
Races(a, b) ==
    /\ a.glob = b.glob /\ a.id = b.id
    /\ (a.glob # "" \/ a.id # <<>>)
    /\ IF a.wg # "" \/ b.wg # ""
       THEN \* WaitGroup: an Add that starts from zero must come before Wait
            a.wg # "" /\ b.wg # "" /\ a.wg # b.wg /\ a.path = b.path
       ELSE /\ (a.w \/ b.w)
            /\ ~(a.atom /\ b.atom)   \* two sync/atomic operations do not race
            /\ IF a.hdr THEN IsPrefix(b.path, a.path)
               ELSE IF b.hdr THEN IsPrefix(a.path, b.path)
               ELSE IsPrefix(a.path, b.path) \/ IsPrefix(b.path, a.path)
\* Both goroutines could take their step now, so nothing orders the two.
NoDataRace ==
    \A g, h \in DOMAIN routines : g # h => ~Races(Access(g), Access(h))
`)
	return b.String()
}

// ---- module ----

const prelude = `Nil == [id |-> <<>>, path |-> <<>>]
\* An interface holding nothing; also "no panic in progress".
NoValue == [type |-> "", val |-> <<>>]

\* Go's integer division and remainder truncate towards zero.
GoDiv(a, b) == IF (a >= 0) = (b >= 0) THEN (IF a >= 0 THEN a ELSE 0 - a) \div (IF b >= 0 THEN b ELSE 0 - b)
               ELSE 0 - ((IF a >= 0 THEN a ELSE 0 - a) \div (IF b >= 0 THEN b ELSE 0 - b))
GoMod(a, b) == a - b * GoDiv(a, b)

\* A float is an exact fraction [n, d] in lowest terms with d > 0. There is
\* no rounding, no infinity and no NaN.
RECURSIVE Gcd(_, _)
Gcd(a, b) == IF b = 0 THEN a ELSE Gcd(b, a % b)
Rat(a, b) ==
    LET sign == IF b < 0 THEN 0 - 1 ELSE 1
        div == Gcd(IF a < 0 THEN 0 - a ELSE a, IF b < 0 THEN 0 - b ELSE b)
    IN [n |-> (sign * a) \div (IF div = 0 THEN 1 ELSE div), d |-> (sign * b) \div (IF div = 0 THEN 1 ELSE div)]
RatAdd(a, b) == Rat(a.n * b.d + b.n * a.d, a.d * b.d)
RatSub(a, b) == Rat(a.n * b.d - b.n * a.d, a.d * b.d)
RatMul(a, b) == Rat(a.n * b.n, a.d * b.d)
RatDiv(a, b) == Rat(a.n * b.d, a.d * b.n)
RatLess(a, b) == a.n * b.d < b.n * a.d

\* A Go string is the sequence of its bytes. Digits(n) is n written in
\* decimal, and SeqLess orders two strings as Go does.
RECURSIVE Digits(_)
Digits(n) ==
    IF n < 0 THEN <<45>> \o Digits(0 - n)
    ELSE IF n < 10 THEN <<48 + n>>
    ELSE Digits(n \div 10) \o <<48 + (n % 10)>>
RECURSIVE SeqLess(_, _)
SeqLess(a, b) ==
    IF b = <<>> THEN FALSE
    ELSE IF a = <<>> THEN TRUE
    ELSE IF a[1] # b[1] THEN a[1] < b[1]
    ELSE SeqLess(Tail(a), Tail(b))

\* A pointer is the id of a heap object plus the path to the pointee inside it.
RECURSIVE Get(_, _), Put(_, _, _)
Get(v, path) == IF path = <<>> THEN v ELSE Get(v[Head(path)], Tail(path))
Put(v, path, x) == IF path = <<>> THEN x ELSE [v EXCEPT ![Head(path)] = Put(v[Head(path)], Tail(path), x)]
PtrAt(p, path) == [id |-> p.id, path |-> p.path \o path]
Deref(p) == Get(heap[p.id], p.path)
Store(hp, p, x) == [hp EXCEPT ![p.id] = Put(hp[p.id], p.path, x)]

\* A Go map is a heap object holding a function from keys to values. A nil
\* map reads as empty.
EmptyMap == [k \in {} |-> 0]
MapHas(p, k) == p # Nil /\ k \in DOMAIN heap[p.id]
MapGet(p, k, zero) == IF MapHas(p, k) THEN heap[p.id][k] ELSE zero
MapLen(p) == IF p = Nil THEN 0 ELSE Cardinality(DOMAIN heap[p.id])
MapKeys(p) == IF p = Nil THEN {} ELSE DOMAIN heap[p.id]
MapPut(hp, p, k, x) == [hp EXCEPT ![p.id] = (k :> x) @@ hp[p.id]]
MapDel(hp, p, k) ==
    IF p = Nil THEN hp ELSE [hp EXCEPT ![p.id] = [j \in DOMAIN hp[p.id] \ {k} |-> hp[p.id][j]]]

\* A slice is a view onto an array on the heap: [arr, off, len, cap]. Seg(s)
\* is the elements it covers, and Overwrite(a, at, vals) is the array a with
\* vals written from position at + 1.
RECURSIVE Zeros(_, _)
Zeros(k, z) == IF k <= 0 THEN <<>> ELSE <<z>> \o Zeros(k - 1, z)
Seg(s) == IF s.len = 0 THEN <<>> ELSE SubSeq(Deref(s.arr), s.off + 1, s.off + s.len)
Overwrite(a, at, vals) == SubSeq(a, 1, at) \o vals \o SubSeq(a, at + Len(vals) + 1, Len(a))

\* The lock of a sync.Cond is a *sync.Mutex, a *sync.RWMutex (its write
\* lock) or the read side of one, from RLocker.
LockerHeld(l) ==
    CASE l.type = "*sync.Mutex" -> Deref(l.val)
      [] l.type = "*sync.RWMutex" -> Deref(l.val).w
      [] OTHER -> Deref(l.val).r > 0
LockerFree(l) ==
    CASE l.type = "*sync.Mutex" -> ~Deref(l.val)
      [] l.type = "*sync.RWMutex" -> ~Deref(l.val).w /\ Deref(l.val).r = 0
      [] OTHER -> ~Deref(l.val).w /\ Deref(l.val).want = 0
LockerSet(hp, l, on) ==
    Store(hp, l.val,
          CASE l.type = "*sync.Mutex" -> on
            [] l.type = "*sync.RWMutex" -> [Deref(l.val) EXCEPT !.w = on]
            [] OTHER -> [Deref(l.val) EXCEPT !.r = IF on THEN @ + 1 ELSE @ - 1])

\* Each goroutine has a call stack; the last frame is the running one.
Stack(g) == routines[g].stack
Top(g) == Stack(g)[Len(Stack(g))]
At(g, label) == Top(g).pc = label
ReplaceTop(g, f) == [Stack(g) EXCEPT ![Len(Stack(g))] = f]
SetTop(g, f) == [routines EXCEPT ![g].stack = ReplaceTop(g, f)]
\* Heap objects, channels and goroutines are named after their creator: the
\* n-th object g makes is Append(g, n), and so is the n-th goroutine it starts.
NewId(g) == Append(g, routines[g].n + 1)
Bump(g, f) == [routines EXCEPT ![g].stack = ReplaceTop(g, f), ![g].n = @ + 1]
Call(g, f, callee) == [routines EXCEPT ![g].stack = Append(ReplaceTop(g, f), callee)]
Spawn(g, f, callee) ==
    (Append(g, routines[g].kids + 1) :> [stack |-> <<callee>>, n |-> 0, kids |-> 0, ret |-> <<>>, pan |-> NoValue])
        @@ [routines EXCEPT ![g].stack = ReplaceTop(g, f), ![g].kids = @ + 1]

\* a comes before b: the order in which goroutines take invisible steps.
RECURSIVE Before(_, _)
Before(a, b) ==
    IF a = <<>> \/ b = <<>> THEN Len(a) < Len(b)
    ELSE IF a[1] # b[1] THEN a[1] < b[1]
    ELSE Before(Tail(a), Tail(b))
`

func (em *emitter) module(init *State) string {
	p := em.p
	var b strings.Builder
	fmt.Fprintf(&b, "---- MODULE %s ----\n", p.Name)
	fmt.Fprintf(&b, "\\* Generated by gotlaplus from %s. Regenerate it rather than editing it.\n", filepath.Base(p.File))
	b.WriteString("\\*\n\\* Every statement of the Go code is one action below, with its source line\n")
	b.WriteString("\\* above it. A statement that reads or writes memory other goroutines can\n")
	b.WriteString("\\* see, or that uses a lock, a WaitGroup or a channel, can interleave with\n")
	b.WriteString("\\* the other goroutines. Everything else runs straight through.\n")
	b.WriteString("EXTENDS Integers, Sequences, FiniteSets, TLC\n\nVARIABLES\n")
	for _, g := range p.Globals {
		fmt.Fprintf(&b, "    %s,   \\* var %s %s   (%s:%d)\n", em.global(g.Name), g.Name, g.Type, filepath.Base(g.Pos.Filename), g.Pos.Line)
	}
	b.WriteString("    heap,       \\* variables reached through a pointer or shared with a closure\n")
	b.WriteString("    chans,      \\* channels: capacity, buffered values, closed\n")
	b.WriteString("    routines    \\* goroutines: call stack, creation counters, last call's results\n\n")
	fmt.Fprintf(&b, "vars == <<%s, routines>>\n\n", strings.Join(em.shared(), ", "))
	b.WriteString(prelude)
	var recoverers []string
	for _, name := range p.Order {
		if f := p.Funcs[name]; f != nil && f.Recovers {
			recoverers = append(recoverers, tlaString(name))
		}
	}
	b.WriteString("\n\\* A panic stops the goroutine where it is, unless a deferred call that is\n\\* still to run calls recover. Then the stack unwinds through the deferred\n\\* calls instead.\n")
	b.WriteString("Recoverers == {" + strings.Join(recoverers, ", ") + "}\n")
	b.WriteString("CanRecover(g) ==\n    \\E i \\in 1..Len(Stack(g)) : \\E j \\in 1..Len(Stack(g)[i].defers) : Stack(g)[i].defers[j].fn \\in Recoverers\n")
	b.WriteString("Panic(g, v) ==\n    " + indent(conj(
		"routines' = IF CanRecover(g)\n             THEN [routines EXCEPT ![g].stack = ReplaceTop(g, [Top(g) EXCEPT !.pc = \"return\"]), ![g].pan = v]\n             ELSE SetTop(g, [Top(g) EXCEPT !.pc = \"panic\"])",
		em.unchanged()), 4) + "\n\n")

	// Frames.
	b.WriteString("\\* The frame a function starts with: its parameters, and its other locals at\n\\* their zero values.\n")
	var cases []string
	for _, name := range p.Order {
		f := p.Funcs[name]
		if name == "$init" || f == nil {
			continue
		}
		fields := []string{"pc |-> " + em.label(f, 0)}
		isParam := map[string]string{}
		var formals []string
		for i, prm := range f.Params {
			isParam[prm] = fmt.Sprintf("arg%d", i+1)
			formals = append(formals, isParam[prm])
		}
		for _, l := range f.Locals {
			if isParam[l.Name] != "" {
				fields = append(fields, l.Name+" |-> "+isParam[l.Name])
			} else {
				fields = append(fields, l.Name+" |-> "+tlaValue(l.Zero))
			}
		}
		exit := `""`
		if f.Exit >= 0 {
			exit = em.label(f, f.Exit)
		}
		fields = append(fields, "defers |-> <<>>", "ret |-> "+tlaValue(Seq(f.ZeroRets)), "exit |-> "+exit)
		head := "Frame_" + fnIdent(name)
		var argv []string
		for i := range f.Params {
			argv = append(argv, fmt.Sprintf("args[%d]", i+1))
		}
		if len(f.Params) > 0 {
			head += "(" + strings.Join(formals, ", ") + ")"
		}
		fmt.Fprintf(&b, "%s ==\n    [%s]\n", head, strings.Join(fields, ", "))
		cases = append(cases, "fn = "+tlaString(name)+" -> "+em.frameCall(name, argv))
	}
	b.WriteString("NewFrame(fn, args) ==\n    CASE " + strings.Join(cases, "\n      [] ") + "\n\n")
	b.WriteString(em.channelTables())
	b.WriteString("\n")

	// Actions.
	var run, internal []string
	for _, name := range p.Order {
		f := p.Funcs[name]
		if name == "$init" || f == nil {
			continue
		}
		fmt.Fprintf(&b, "\\* ---- %s ----\n\n", strings.TrimPrefix(name, "$"))
		for _, in := range f.Instrs {
			b.WriteString(em.instr(f, in))
			b.WriteString("\n")
			run = append(run, in.Label+"(g)")
			if !in.Visible() {
				internal = append(internal, `"`+in.Label+`"`)
			}
		}
	}
	internal = append(internal, `"return"`)

	b.WriteString(`\* Returning: run the deferred calls, last one first. Then, if a panic is
\* still unwinding, carry on in the caller; otherwise hand the results to
\* the caller. A goroutine whose last frame returns is gone.
Return(g) ==
    /\ At(g, "return")
    /\ LET f == Top(g)
           s == Stack(g)
       IN IF f.defers # <<>>
          THEN LET d == f.defers[Len(f.defers)] IN
               routines' = Call(g, [f EXCEPT !.defers = SubSeq(@, 1, Len(@) - 1)], NewFrame(d.fn, d.args))
          ELSE IF routines[g].pan.type # ""
          THEN IF Len(s) = 1
               THEN routines' = SetTop(g, [f EXCEPT !.pc = "panic"])
               ELSE routines' = [routines EXCEPT ![g].stack = [SubSeq(s, 1, Len(s) - 1) EXCEPT ![Len(s) - 1].pc = "return"]]
          ELSE IF f.exit # ""
          THEN routines' = SetTop(g, [f EXCEPT !.pc = f.exit])   \* read the named results
          ELSE IF Len(s) = 1
          THEN routines' = [h \in DOMAIN routines \ {g} |-> routines[h]]
          ELSE routines' = [routines EXCEPT ![g].stack = SubSeq(s, 1, Len(s) - 1), ![g].ret = f.ret]
`)
	if u := em.unchanged(); u != "" {
		b.WriteString("    /\\ " + u + "\n")
	}
	b.WriteString("\nRun(g) ==\n")
	for _, r := range append(run, "Return(g)") {
		b.WriteString("    \\/ " + r + "\n")
	}
	b.WriteString("\n\\* Steps no other goroutine can see or affect. They are taken at once, one\n\\* goroutine at a time, which loses no behaviour and saves many states.\n")
	sort.Strings(internal)
	b.WriteString("Internal(g) == Top(g).pc \\in\n    {" + wrap(internal, 100, "     ") + "}\n\n")

	// Init.
	var inits []string
	for _, g := range p.Globals {
		inits = append(inits, em.global(g.Name)+" = "+tlaValue(init.globals[g.Name]))
	}
	heap := "<<>>"
	ids := sortedKeys(init.heap)
	for i := len(ids) - 1; i >= 0; i-- {
		heap = "(" + tlaID(ids[i]) + " :> " + tlaValue(init.heap[ids[i]]) + ") @@ " + heap
	}
	inits = append(inits, "heap = "+heap)
	chans := "<<>>"
	ids = sortedKeys(init.chans)
	for i := len(ids) - 1; i >= 0; i-- {
		c := init.chans[ids[i]]
		chans = fmt.Sprintf("(%s :> [cap |-> %d, buf |-> %s, closed |-> %s, mode |-> %d]) @@ %s", tlaID(ids[i]), c.cap, tlaValue(c.buf), tlaValue(c.closed), c.mode, chans)
	}
	inits = append(inits, "chans = "+chans)
	rs := "<<>>"
	ids = sortedKeys(init.gs)
	for i := len(ids) - 1; i >= 0; i-- {
		g := init.gs[ids[i]]
		rs = fmt.Sprintf("(%s :> [stack |-> <<%s>>, n |-> %d, kids |-> 0, ret |-> <<>>, pan |-> NoValue]) @@ %s", tlaID(ids[i]), em.frameCall(g.stack[0].fn.Name, nil), g.n, rs)
	}
	inits = append(inits, "routines = "+rs)
	b.WriteString("Init ==\n    " + indent(conj(inits...), 4) + "\n\n")

	b.WriteString(`Next ==
    IF \E g \in DOMAIN routines : Internal(g)
    THEN LET g == CHOOSE g \in DOMAIN routines :
                      Internal(g) /\ \A h \in DOMAIN routines : (Internal(h) /\ h # g) => Before(g, h)
         IN Run(g)
    ELSE \/ \E g \in DOMAIN routines : Run(g)
         \/ (DOMAIN routines = {} /\ UNCHANGED vars)   \* every goroutine has finished

Spec == Init /\ [][Next]_vars

\* ---- what must hold ----

NoPanic == \A g \in DOMAIN routines : Top(g).pc # "panic"
`)
	if p.Race {
		b.WriteString("\n" + em.accessTable())
	}
	if p.API && len(p.Invariants) > 0 {
		b.WriteString("\n\\* Invariants are checked between calls, not in the middle of one.\nQuiescent == \\A g \\in DOMAIN routines : Len(g) = 1 => Len(Stack(g)) = 1\n")
	}
	for _, inv := range p.Invariants {
		cond := em.x(inv.Cond, "f")
		if p.API {
			cond = "Quiescent => " + cond
		}
		fmt.Fprintf(&b, "\n\\* %s:%d   func %s() bool\n%s == %s\n", filepath.Base(inv.Pos.Filename), inv.Pos.Line, inv.Name, "Inv_"+inv.Name, cond)
	}
	b.WriteString("\n====\n")
	return b.String()
}

func wrap(items []string, width int, pad string) string {
	var b strings.Builder
	line := 0
	for i, it := range items {
		if i > 0 {
			b.WriteString(", ")
			line += 2
		}
		if line+len(it) > width {
			b.WriteString("\n" + pad)
			line = 0
		}
		b.WriteString(it)
		line += len(it)
	}
	return b.String()
}

func (em *emitter) config() string {
	var b strings.Builder
	b.WriteString("INIT Init\nNEXT Next\nINVARIANT NoPanic\n")
	if em.p.Race {
		b.WriteString("INVARIANT NoDataRace\n")
	}
	for _, inv := range em.p.Invariants {
		b.WriteString("INVARIANT Inv_" + inv.Name + "\n")
	}
	b.WriteString("CHECK_DEADLOCK TRUE\n")
	return b.String()
}
