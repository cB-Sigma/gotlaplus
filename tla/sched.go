package tla

import (
	"fmt"
	"iter"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// One check runs at a time per process: the zero-value primitives find the
// running check through this handle.
var (
	checkMu sync.Mutex
	active  atomic.Pointer[run]
)

var pkgPrefix = reflect.TypeOf(run{}).PkgPath() + "."

// pkgDir is where this package's source lives. Frames are recognised as the
// checker's own by file, not by function name: the closures of generic
// methods are named after the package that instantiated them.
var pkgDir = func() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(file) + string(filepath.Separator)
}()

func internalFile(file string) bool {
	return strings.HasPrefix(file, pkgDir) && !strings.HasSuffix(file, "_test.go") &&
		!strings.ContainsRune(file[len(pkgDir):], filepath.Separator)
}

// callers records where in user code an operation was requested.
type callers [8]uintptr

// here captures the call site. Unwinding the stack is the most expensive part
// of an operation, so it is done only in executions whose locations can be
// shown: recorded traces and the first few executions of a check.
func (r *run) here() (c callers) {
	if r.locate {
		runtime.Callers(2, c[:])
	}
	return
}

// location resolves the innermost frame outside this package.
func (c callers) location() string {
	frames := runtime.CallersFrames(c[:])
	for {
		f, more := frames.Next()
		if f.PC == 0 {
			return ""
		}
		if strings.HasPrefix(f.Function, "runtime.") || strings.HasPrefix(f.Function, "iter.") {
			return ""
		}
		if !internalFile(f.File) {
			return fmt.Sprintf("%s:%d", filepath.Base(f.File), f.Line)
		}
		if !more {
			return ""
		}
	}
}

func goid() uint64 {
	var buf [40]byte
	n := runtime.Stack(buf[:], false)
	// "goroutine 123 [running]:"
	var id uint64
	for _, c := range buf[len("goroutine "):n] {
		if c < '0' || c > '9' {
			break
		}
		id = id*10 + uint64(c-'0')
	}
	return id
}

// object is a piece of model state the scheduler knows about.
type object struct {
	id   string // canonical: creating goroutine's id + creation index
	auto string // display name when the user gave none
	kind string
	name string
	enc  func(e *encoder) // writes the object's state for fingerprints
	show func() string    // renders it for traces

	// For the TLA+ export: the kind of object, its channel capacity, and its
	// current state as a TLA+ expression.
	tkind string
	cap   int
	tlit  func(rec *recorder) string
}

func (o *object) label() string {
	if o.name != "" {
		return o.name
	}
	return o.auto
}

// alt is one way a pending operation can proceed. Ordinary operations have a
// single alt; select has one per case.
type alt struct {
	obj  *object
	verb string // what the goroutine is waiting to do, e.g. "lock mu"

	// ready and fire describe an alt that proceeds on its own. fire applies
	// the effect and returns a description for the trace and the bytes the
	// goroutine observed (folded into its history).
	ready func() bool
	fire  func() (desc string, obs []byte)

	// An alt whose effect is itself a choice (which waiter a Signal wakes)
	// reports how many variants it has in the current state; fireN applies
	// one of them.
	variants func() int
	fireN    func(k int) (desc string, obs []byte)
	// variantOf maps the goroutine a variant acts on back to its index, so a
	// schedule can name the goroutine instead.
	variantOf func(target string) int

	// For the TLA+ export: the operation's kind and its constant arguments.
	tk string
	tv []any
	td int

	// Channel alts are matched by the scheduler: an unbuffered send needs a
	// partner goroutine with a receive alt on the same channel.
	send    *chanCore
	sendVal any
	recv    *chanCore
	deliver func(v any, ok bool)

	def bool // select's default case
}

// identify writes what the alt is, independent of display names: an object's
// automatic name depends on the order objects happened to be created in.
func (a *alt) identify(e *encoder) {
	if a.obj != nil {
		e.string(a.obj.id)
		e.string(a.tk)
	} else {
		e.string(a.verb)
	}
}

type op struct {
	at   callers
	alts []alt
}

type proc struct {
	id       string
	name     string
	fn       func()
	next     func() (struct{}, bool) // switches to the goroutine until it parks
	stop     func()
	park     func(struct{}) bool // called on the goroutine: switch back to the scheduler
	goid     uint64
	started  bool
	done     bool
	exiting  bool
	pending  *op
	chosen   int
	panicMsg string
	last     atomic.Pointer[op] // most recent operation, for the watchdog
	hist     digest
	kids     int
	objs     int
}

func (p *proc) observe(a *alt, obs []byte) {
	var e encoder
	e.raw(p.hist[:])
	a.identify(&e)
	e.raw(obs)
	p.hist = sum(e.buf)
}

type failure struct {
	kind  ViolationKind
	name  string
	msg   string
	at    callers
	stack string
	proc  *proc // the goroutine that failed, if one did
}

type invariant struct {
	name string
	fn   func() bool
}

// choice is one enabled transition: goroutine p takes alt; for a rendezvous,
// partner q simultaneously takes qalt.
type choice struct {
	p       *proc
	alt     int
	q       *proc
	qalt    int
	variant int
}

type run struct {
	cfg      *config
	procs    []*proc
	cur      *proc
	firing   *proc // goroutine whose operation the scheduler is applying
	fresh    []*proc
	objs     []*object
	invs     []invariant
	inInv    bool
	invObjs  int
	aborting bool
	failure  *failure
	foreign  atomic.Pointer[failure]
	live     int       // model goroutines that exist right now
	locate   bool      // capture call sites
	record   bool      // build trace descriptions
	rec      *recorder // when exporting to TLA+: what each goroutine does
	recStep  bool      // the step being fired is the one to record
	newProcs []*proc
	newObjs  []*object
	updOld   any       // value an Update replaced, for the recorder
	shown    []*object // objects in creation order, for traces
	kinds    map[string]int
	enc      encoder
	goids    []uint64 // every goroutine this execution has run a model goroutine on
}

// orphaned is set once a goroutine the checker does not control has been
// seen. Such a goroutine may outlive the check; when it then calls into the
// package it is parked instead of crashing the process with a second error.
var (
	orphaned atomic.Bool
	orphans  sync.Map // goroutine id -> struct{}
)

func isOrphan() bool {
	if !orphaned.Load() {
		return false
	}
	_, ok := orphans.Load(goid())
	return ok
}

func current(what string) *run {
	r := active.Load()
	if r == nil {
		if isOrphan() {
			select {}
		}
		panic("tla: " + what + " used outside a model; call it from the function passed to tla.Check or tla.Run")
	}
	return r
}

func (r *run) register(kind, name string, enc func(*encoder), show func() string, tlit func(*recorder) string) *object {
	o := &object{kind: kind, name: name, enc: enc, show: show, tkind: kind, tlit: tlit}
	r.newObjs = append(r.newObjs, o)
	if name == "" {
		if r.kinds == nil {
			r.kinds = make(map[string]int)
		}
		r.kinds[kind]++
		o.auto = fmt.Sprintf("%s#%d", kind, r.kinds[kind])
	}
	if r.inInv || r.cur == nil {
		r.invObjs++
		o.id = fmt.Sprintf("inv#%d", r.invObjs)
	} else {
		r.cur.objs++
		o.id = fmt.Sprintf("%s#%d", r.cur.id, r.cur.objs)
	}
	// Keep objs ordered by id so fingerprints need no sorting.
	i := len(r.objs)
	r.objs = append(r.objs, o)
	for ; i > 0 && r.objs[i-1].id > o.id; i-- {
		r.objs[i] = r.objs[i-1]
	}
	r.objs[i] = o
	r.shown = append(r.shown, o)
	return o
}

func (r *run) spawn(name string, fn func()) *proc {
	p := &proc{fn: fn}
	if r.cur == nil {
		p.id, p.name = "0", "main"
	} else {
		r.cur.kids++
		p.id = fmt.Sprintf("%s.%d", r.cur.id, r.cur.kids)
		// A goroutine starts out knowing whatever its parent captured for
		// it, so its history begins from the parent's at the time of the go.
		var e encoder
		e.raw(r.cur.hist[:])
		e.int(int64(r.cur.kids))
		p.hist = sum(e.buf)
		p.name = name
		if p.name == "" {
			p.name = "g" + strings.TrimPrefix(p.id, "0.")
		}
	}
	// Keep procs ordered by id: that order is the canonical one.
	i := len(r.procs)
	r.procs = append(r.procs, p)
	for ; i > 0 && r.procs[i-1].id > p.id; i-- {
		r.procs[i] = r.procs[i-1]
	}
	r.procs[i] = p
	r.fresh = append(r.fresh, p)
	r.newProcs = append(r.newProcs, p)
	return p
}

// unwind is the panic value used to tear a model goroutine down: on abort,
// or after a failed assertion. Deferred functions run on the way out.
type unwind struct{}

func (p *proc) main(r *run) {
	p.goid = goid()
	r.goids = append(r.goids, p.goid)
	defer func() {
		r.live--
		v := recover()
		if _, ok := v.(unwind); !ok && v != nil && !r.aborting && r.failure == nil {
			if me, ok := v.(*modelError); ok {
				r.failure = &failure{kind: modelFault, msg: me.msg}
			} else {
				r.failure = &failure{kind: Panic, msg: fmt.Sprint(v), stack: userStack(debug.Stack()), proc: p}
			}
		}
		p.done = true
		p.pending = nil
	}()
	p.fn()
}

// userStack trims a panic stack down to the model's own frames: everything
// above the runtime's panic machinery goes, and so do this package's frames,
// which say nothing about the model.
func userStack(b []byte) string {
	s := string(b)
	if i := strings.Index(s, "panic("); i >= 0 {
		if j := strings.Index(s[i:], "\n"); j >= 0 {
			rest := s[i+j+1:]
			if k := strings.Index(rest, "\n"); k >= 0 {
				s = rest[k+1:]
			}
		}
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	var out []string
	for i := 0; i+1 < len(lines); i += 2 {
		fn, file := lines[i], lines[i+1]
		if strings.HasPrefix(fn, pkgPrefix+"(*proc).main") {
			break
		}
		path := strings.TrimSpace(file)
		if i := strings.LastIndex(path, ":"); i >= 0 {
			path = path[:i]
		}
		internal := internalFile(path)
		if internal || strings.HasPrefix(fn, "runtime.") || strings.HasPrefix(fn, "iter.") {
			continue
		}
		out = append(out, fn, file)
	}
	return strings.Join(out, "\n")
}

// mine reports whether the calling goroutine is p, the model goroutine the
// scheduler switched to. Asking the runtime who we are is slow, so it is only
// done when the process holds a goroutine the check cannot account for: a go
// statement in the model always leaves one while it runs.
func (r *run) mine(p *proc) bool {
	if p == nil {
		return false
	}
	if runtime.NumGoroutine() == r.cfg.baseline+r.live {
		return true
	}
	return goid() == p.goid
}

// stray reports an operation attempted by a goroutine the run does not
// control, then parks that goroutine for good.
func (r *run) stray(what string, at callers) {
	if !r.locate {
		runtime.Callers(3, at[:])
	}
	where := ""
	if loc := at.location(); loc != "" {
		where = " at " + loc
	}
	f := &failure{kind: modelFault, at: at,
		msg: what + where + " was called from a goroutine the checker does not control. Start model goroutines with tla.Go (or WaitGroup.Go), not the go statement"}
	r.foreign.CompareAndSwap(nil, f)
	select {
	case r.cfg.strayed <- f:
	default:
	}
	select {}
}

// leftBehind looks, at the end of an execution, for goroutines that a model
// goroutine started with the go statement and that are still alive. One that
// never calls into the package would otherwise go unnoticed, and one that
// calls in late would do it after the check is over.
//
// The goroutine count is a cheap first test; only when it is off does this
// read every stack and look for "created by ... in goroutine N" naming one of
// the execution's own goroutines.
func (r *run) leftBehind() *failure {
	n := runtime.NumGoroutine() - r.live
	if n < r.cfg.baseline {
		// Something unrelated was still exiting when the check began.
		r.cfg.baseline = n
	}
	if n <= r.cfg.baseline {
		return nil
	}
	buf := make([]byte, 64<<10)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	type started struct {
		self, parent uint64
		site         string // the go statement: "function\n\tfile:line +0x.."
	}
	var all []started
	sites := map[string]bool{}
	for _, g := range strings.Split(string(buf), "\n\n") {
		i := strings.LastIndex(g, "\ncreated by ")
		if i < 0 {
			continue
		}
		by := g[i+len("\ncreated by "):]
		line, where, _ := strings.Cut(by, "\n")
		fn, parent, ok := strings.Cut(line, " in goroutine ")
		if !ok || strings.HasPrefix(fn, "iter.") {
			continue // a model goroutine, or one with no known parent
		}
		st := started{site: fn + "\n" + strings.TrimSpace(where)}
		fmt.Sscanf(g, "goroutine %d ", &st.self)
		st.parent, _ = strconv.ParseUint(strings.TrimSpace(parent), 10, 64)
		all = append(all, st)
		if slices.Contains(r.goids, st.parent) {
			sites[st.site] = true
		}
	}
	var found *failure
	for _, st := range all {
		// Goroutines from the same go statement in earlier executions are
		// strays too, though their parents are gone.
		if !sites[st.site] {
			continue
		}
		orphans.Store(st.self, struct{}{})
		orphaned.Store(true)
		if found != nil || !slices.Contains(r.goids, st.parent) {
			continue
		}
		_, where, _ := strings.Cut(st.site, "\n")
		if j := strings.LastIndex(where, " +0x"); j >= 0 {
			where = where[:j]
		}
		if j := strings.LastIndexByte(where, '/'); j >= 0 {
			where = where[j+1:]
		}
		found = &failure{kind: modelFault,
			msg: "the model started a goroutine with the go statement at " + where + ", and the checker cannot schedule it. Start model goroutines with tla.Go (or WaitGroup.Go), not the go statement"}
	}
	return found
}

// do is called on a model goroutine: publish the pending operation, hand
// control to the scheduler, and return once the scheduler has fired one of the
// operation's alts. ok is false when the goroutine is being torn down.
func (r *run) do(what string, o *op) (chosen int, ok bool) {
	if r.inInv {
		panic(modelErrorf("%s is a scheduling operation and cannot be used inside an invariant; read state with Load", what))
	}
	if r.cfg.dead.Load() {
		select {} // the watchdog gave up on this search
	}
	p := r.cur
	if !r.mine(p) {
		r.stray(what, o.at)
	}
	if p.exiting {
		return 0, false
	}
	if r.locate {
		p.last.Store(o)
	}
	if r.aborting {
		p.exiting = true
		panic(unwind{})
	}
	p.pending = o
	p.park(struct{}{})
	if r.aborting {
		p.exiting = true
		panic(unwind{})
	}
	if p.panicMsg != "" {
		msg := p.panicMsg
		p.panicMsg = ""
		panic(msg)
	}
	return p.chosen, true
}

// step is do for the common single-alt operation.
func (r *run) step(what, tk string, tv []any, o *object, verb string, ready func() bool, fire func() (string, []byte)) bool {
	_, ok := r.do(what, &op{at: r.here(), alts: []alt{{obj: o, verb: verb, ready: ready, fire: fire, tk: tk, tv: tv}}})
	return ok
}

func always() bool { return true }

// say formats a trace description, but only in executions that record one.
func (r *run) say(format string, args ...any) string {
	if !r.record {
		return ""
	}
	return fmt.Sprintf(format, args...)
}

// cur0 is the goroutine whose operation is being applied; effects use it to
// make that goroutine panic when it resumes.
func (r *run) cur0() *proc { return r.firing }

// resume runs p until it parks, then runs any goroutines it spawned up to
// their first operation: a new goroutine has no effect on shared state before
// that, so starting it is not a separate transition.
func (r *run) resume(p *proc) {
	r.cur = p
	r.cfg.running.Store(p)
	r.cfg.progress.Add(1)
	if !p.started {
		p.started = true
		r.live++
		p.next, p.stop = iter.Pull(func(yield func(struct{}) bool) {
			p.park = yield
			p.main(r)
		})
	}
	p.next()
	for len(r.fresh) > 0 && r.failure == nil {
		q := r.fresh[0]
		r.fresh = r.fresh[1:]
		r.resume(q)
	}
}

// abort unwinds every goroutine of the run. Deferred functions run; tla
// operations inside them return immediately.
func (r *run) abort() {
	r.aborting = true
	for _, p := range r.procs {
		if !p.started {
			p.done = true
			continue
		}
		if !p.done {
			r.cur = p
			r.cfg.progress.Add(1)
			p.next()
		}
		p.stop()
	}
}

func (r *run) sortedProcs() []*proc {
	ps := make([]*proc, 0, len(r.procs))
	for _, p := range r.procs {
		if !p.done {
			ps = append(ps, p)
		}
	}
	return ps
}

// enabled lists every transition possible in the current state, in a
// canonical order so that an index into it identifies the same transition in
// every execution that reaches this state.
func (r *run) enabled() []choice {
	ps := r.procs
	var out []choice
	for _, p := range ps {
		if p.done {
			continue
		}
		def := -1
		solo := false
		for i := range p.pending.alts {
			a := &p.pending.alts[i]
			switch {
			case a.def:
				def = i
			case a.send != nil && !a.send.closed && a.send.cap == 0:
				for _, q := range ps {
					if q == p || q.done {
						continue
					}
					for j := range q.pending.alts {
						if q.pending.alts[j].recv == a.send {
							out = append(out, choice{p: p, alt: i, q: q, qalt: j})
						}
					}
				}
			case a.ready():
				solo = true
				n := 1
				if a.variants != nil {
					n = max(a.variants(), 1)
				}
				for k := 0; k < n; k++ {
					out = append(out, choice{p: p, alt: i, variant: k})
				}
			}
		}
		// default runs when no case can proceed on its own. A rendezvous
		// partner that is merely pending does not suppress it: that partner
		// may not have reached its channel operation yet in real time.
		if def >= 0 && !solo {
			out = append(out, choice{p: p, alt: def})
		}
	}
	return out
}

// fire applies one transition and runs the goroutines involved up to their
// next operations. It returns the trace description of what happened.
func (r *run) fire(c choice) (who, what, where string) {
	a := &c.p.pending.alts[c.alt]
	if r.record {
		who, where = c.p.name, c.p.pending.at.location()
	}
	var rc *stepRec
	if r.rec != nil && r.recStep {
		rc = r.rec.begin(r, c)
	}
	if c.q != nil {
		b := &c.q.pending.alts[c.qalt]
		v := a.sendVal
		enc := encodeOne(v)
		b.deliver(v, true)
		c.p.observe(a, nil)
		c.q.observe(b, append(enc, 1))
		c.q.chosen = c.qalt
		if rc != nil {
			rc.obsP, rc.obsQ = "-", r.rec.atomBytes(enc)
		}

		if r.record {
			what = fmt.Sprintf("send %s <- %s, received by %s at %s", a.obj.label(), show(v), c.q.name, c.q.pending.at.location())
		}
	} else {
		r.firing = c.p
		var desc string
		var obs []byte
		if a.fireN != nil {
			desc, obs = a.fireN(c.variant)
		} else {
			desc, obs = a.fire()
		}
		c.p.observe(a, obs)
		what = desc
		if rc != nil {
			rc.solo(r, a, obs)
		}
	}
	c.p.chosen = c.alt
	r.newProcs, r.newObjs = r.newProcs[:0], r.newObjs[:0]
	r.resume(c.p)
	if rc != nil {
		rc.after(r, c.p, rc.fromP, c.alt, rc.obsP)
	}
	if c.q != nil && r.failure == nil {
		r.newProcs, r.newObjs = r.newProcs[:0], r.newObjs[:0]
		r.resume(c.q)
		if rc != nil {
			rc.after(r, c.q, rc.fromQ, c.qalt, rc.obsQ)
		}
	}
	return
}

// settle is called after every transition: pick up failures raised while the
// goroutines ran, then evaluate invariants in the new state.
func (r *run) settle(checkInvariants bool) {
	if f := r.foreign.Load(); f != nil && r.failure == nil {
		r.failure = f
	}
	if r.failure != nil && r.failure.kind == modelFault {
		panic(&modelError{msg: r.failure.msg})
	}
	if r.failure != nil || !checkInvariants {
		return
	}
	r.inInv = true
	defer func() { r.inInv = false }()
	for _, inv := range r.invs {
		if !r.evalInvariant(inv) {
			r.failure = &failure{kind: InvariantViolated, name: inv.name}
			return
		}
	}
}

func (r *run) evalInvariant(inv invariant) (ok bool) {
	defer func() {
		if v := recover(); v != nil {
			if me, isModel := v.(*modelError); isModel {
				panic(me)
			}
			panic(modelErrorf("invariant %q panicked: %v", inv.name, v))
		}
	}()
	return inv.fn()
}

func (r *run) fingerprint() digest {
	e := &r.enc
	e.reset()
	for _, o := range r.objs {
		e.string(o.id)
		o.enc(e)
	}
	for _, p := range r.procs {
		e.string(p.id)
		e.bool(p.done)
		e.raw(p.hist[:])
	}
	return sum(e.buf)
}

func (r *run) snapshot() []VarState {
	var out []VarState
	for _, o := range r.shown {
		if o.show == nil {
			continue
		}
		out = append(out, VarState{Name: o.label(), Value: o.show()})
	}
	return out
}

// blocked describes every unfinished goroutine and what it is waiting for.
func (r *run) blocked() []string {
	var out []string
	for _, p := range r.sortedProcs() {
		var verbs []string
		for i := range p.pending.alts {
			if !p.pending.alts[i].def {
				verbs = append(verbs, p.pending.alts[i].verb)
			}
		}
		out = append(out, fmt.Sprintf("%s is blocked at %s: %s", p.name, p.pending.at.location(), strings.Join(verbs, " or ")))
	}
	return out
}

// outcome is what one execution of a schedule prefix learned about the state
// it ended in.
type outcome struct {
	fp       digest
	choices  []choiceKey
	fail     *failure
	blocked  []string
	steps    []Step
	indices  []int32 // enabled-set index of each keyed step, when recording
	finished bool    // every goroutine ran to completion
}

// exec runs the model from the start, following prefix. If parent is non-nil
// the state before the last step must fingerprint to it; a mismatch means the
// model did not behave the same way twice.
// choiceKey names a transition by the goroutines involved rather than by its
// index among the enabled ones, so that following a known schedule does not
// need the enabled set recomputed at every step.
type choiceKey struct {
	p, q               string
	alt, qalt, variant int32
	target             string // for a variant named by the goroutine it acts on
}

func (r *run) find(id string) *proc {
	for _, p := range r.procs {
		if p.id == id {
			return p
		}
	}
	return nil
}

// resolve turns a key back into a choice, or reports that the model no longer
// offers that transition.
func (r *run) resolve(k choiceKey) (choice, bool) {
	c := choice{p: r.find(k.p), alt: int(k.alt), qalt: int(k.qalt), variant: int(k.variant)}
	if c.p == nil || c.p.done || c.alt >= len(c.p.pending.alts) {
		return c, false
	}
	if k.target != "" {
		a := &c.p.pending.alts[c.alt]
		if a.variantOf == nil {
			return c, false
		}
		if c.variant = a.variantOf(k.target); c.variant < 0 {
			return c, false
		}
	}
	if k.q != "" {
		c.q = r.find(k.q)
		if c.q == nil || c.q.done || c.qalt >= len(c.q.pending.alts) {
			return c, false
		}
	}
	return c, true
}

func keyOf(c choice) choiceKey {
	k := choiceKey{p: c.p.id, alt: int32(c.alt), qalt: int32(c.qalt), variant: int32(c.variant)}
	if c.q != nil {
		k.q = c.q.id
	}
	return k
}

// pick is one step of a schedule: a key when the search already knows the
// transition, otherwise an index into the enabled set (replay tokens).
type pick struct {
	idx int32
	key *choiceKey
}

func (c *config) exec(model func(), prefix []pick, parent *digest, record bool) (out outcome) {
	if c.execs == 0 {
		c.baseline = runtime.NumGoroutine()
	}
	r := &run{cfg: c, locate: record || c.execs < 16 || c.rec != nil, record: record, rec: c.rec}
	c.execs++
	active.Store(r)
	defer func() {
		r.abort()
		active.Store(nil)
	}()

	main := r.spawn("", model)
	r.fresh = nil
	r.resume(main)
	r.settle(len(prefix) == 0)
	if r.rec != nil && len(prefix) == 0 {
		r.rec.initial(r)
	}
	if record {
		out.steps = append(out.steps, Step{Goroutine: "", Op: "initial state", State: r.snapshot()})
	}
	for i, pk := range prefix {
		if r.failure != nil {
			panic(nondeterminism("a failure (%s) appeared %d steps earlier than in the previous execution", r.failure.describe(), len(prefix)-i))
		}
		last := i == len(prefix)-1
		if last && parent != nil {
			if fp := r.fingerprint(); fp != *parent {
				panic(nondeterminism("the state after %d steps differs from the previous execution of the same schedule", i))
			}
		}
		r.recStep = last
		var ch choice
		if pk.key != nil {
			var ok bool
			if ch, ok = r.resolve(*pk.key); !ok {
				panic(nondeterminism("step %d is not possible in this execution although it was in the previous one", i+1))
			}
		} else {
			en := r.enabled()
			if int(pk.idx) >= len(en) {
				panic(modelErrorf("the replay token does not fit this model: step %d picks transition %d but only %d are enabled there. The model has changed since the token was recorded", i+1, pk.idx, len(en)))
			}
			ch = en[pk.idx]
		}
		if record && pk.key != nil {
			// Report the index too, so the schedule can be written as a token.
			for n, e := range r.enabled() {
				if e.p == ch.p && e.alt == ch.alt && e.q == ch.q && e.qalt == ch.qalt && e.variant == ch.variant {
					out.indices = append(out.indices, int32(n))
				}
			}
		} else if record {
			out.indices = append(out.indices, pk.idx)
		}
		who, what, where := r.fire(ch)
		r.settle(last)
		if record {
			out.steps = append(out.steps, Step{Index: i + 1, Goroutine: who, Op: what, Location: where, State: r.snapshot()})
		}
	}
	out.fail = r.failure
	if out.fail != nil && out.fail.kind == InvariantViolated && r.rec != nil {
		r.rec.bad(r)
	}
	if out.fail == nil {
		en := r.enabled()
		out.choices = make([]choiceKey, len(en))
		for i, ch := range en {
			out.choices[i] = keyOf(ch)
		}
		out.finished = len(r.sortedProcs()) == 0
		if len(en) == 0 && !out.finished {
			out.blocked = r.blocked()
		}
		out.fp = r.fingerprint()
		r.checkBehaviour()
		if f := r.leftBehind(); f != nil {
			panic(&modelError{msg: f.msg})
		}
	}
	return out
}

// behaviourKey identifies a goroutine at a point in its life: everything it
// has observed through tla operations so far.
type behaviourKey struct {
	id   string
	hist digest
}

// checkBehaviour enforces the rule the whole search rests on: what a goroutine
// does next is a function of what it has observed through tla operations. If
// the same goroutine, with the same observations, is about to do two different
// things in two executions, it is reading something the checker cannot see (a
// plain variable another goroutine wrote, map order, the clock), and states
// that differ in that hidden input would be merged. That is reported rather
// than explored wrongly.
func (r *run) checkBehaviour() {
	c := r.cfg
	if c.behaviour == nil {
		c.behaviour = make(map[behaviourKey]digest)
	}
	e := &r.enc
	for _, p := range r.procs {
		if p.done {
			continue
		}
		e.reset()
		for i := range p.pending.alts {
			a := &p.pending.alts[i]
			a.identify(e)
			e.bool(a.def)
			for _, v := range a.tv {
				e.any(v)
			}
			e.byte(0xff)
		}
		sig := sum(e.buf)
		key := behaviourKey{p.id, p.hist}
		if prev, ok := c.behaviour[key]; !ok {
			c.behaviour[key] = sig
		} else if prev != sig {
			verbs := make([]string, len(p.pending.alts))
			for i := range p.pending.alts {
				verbs[i] = p.pending.alts[i].verb
			}
			at := ""
			if loc := p.pending.at.location(); loc != "" {
				at = " at " + loc
			}
			panic(modelErrorf("goroutine %s is about to %s%s, but in another execution it had seen exactly the same results from its tla operations and did something different. "+
				"It is reading state the checker cannot see: most often a plain variable that another goroutine writes, otherwise map iteration order, time or randomness. "+
				"Put data shared between goroutines in a tla.Var (or pass it over a tla.Chan), and use tla.Choose for nondeterministic choices",
				p.name, strings.Join(verbs, " or "), at))
		}
	}
}

func nondeterminism(format string, args ...any) *modelError {
	return modelErrorf("the model is not deterministic: "+format+". Model code must not depend on map iteration order, time, randomness or goroutines started with the go statement; use tla.Choose for nondeterministic choices", args...)
}

func (f *failure) describe() string {
	switch f.kind {
	case InvariantViolated:
		return fmt.Sprintf("invariant %q violated", f.name)
	case AssertionFailed:
		return "assertion failed: " + f.msg
	case Panic:
		return "panic: " + f.msg
	case Deadlock:
		return "deadlock"
	}
	return f.msg
}
