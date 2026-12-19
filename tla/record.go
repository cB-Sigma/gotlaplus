package tla

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"sort"
	"strconv"
)

// The recorder captures, during a native search, what each goroutine does in
// response to everything it can observe: a tree of nodes (one per distinct
// history) whose edges are labelled with the operation taken and the result
// seen. Emitted as TLA+ tables next to TLA+ definitions of the primitives,
// that is enough for TLC to explore every interleaving on its own.

type nodeKey struct {
	proc string
	hist digest
}

// ralt is one alternative of a node's pending operation, in export form.
type ralt struct {
	k, o, v, w string
	d          int
}

type rnode struct {
	id           int
	proc         string
	done, failed bool
	alts         []ralt
	where        string
}

type edgeKey struct {
	from, alt int
	obs       string
}

type spawnRec struct {
	proc string
	node int
}

type createRec struct{ obj, lit string }

type redge struct {
	to      int
	halt    bool   // the model failed during this step; nothing ran after it
	nv      string // for an Update: the new value
	spawns  []spawnRec
	creates []createRec
}

type robj struct {
	id, kind, name string
	cap            int
}

type badState struct {
	objs  map[string]string
	nodes map[string]int
}

type recorder struct {
	nodes    map[nodeKey]*rnode
	list     []*rnode
	edges    map[edgeKey]*redge
	atoms    map[string]string // canonical encoding -> atom name
	atomText []string          // atom index -> Go rendering
	objs     map[string]*robj
	procs    map[string]string // id -> display name
	init     *redge
	bads     map[string]badState
}

func newRecorder() *recorder {
	return &recorder{
		nodes: make(map[nodeKey]*rnode),
		edges: make(map[edgeKey]*redge),
		atoms: make(map[string]string),
		objs:  make(map[string]*robj),
		procs: make(map[string]string),
		bads:  make(map[string]badState),
	}
}

func (rec *recorder) quote(s string) string { return strconv.Quote(s) }

func tlaBool(b bool) string {
	if b {
		return "TRUE"
	}
	return "FALSE"
}

// atom names a Go value. Values are opaque to TLA+: the spec only moves them
// around and compares them for equality, which is exactly what the canonical
// encoding decides.
func (rec *recorder) atom(v any) string {
	enc := encodeOne(v)
	if name, ok := rec.atoms[string(enc)]; ok {
		return name
	}
	return rec.newAtom(enc, show(v))
}

func (rec *recorder) atomBytes(enc []byte) string {
	if name, ok := rec.atoms[string(enc)]; ok {
		return name
	}
	return rec.newAtom(enc, fmt.Sprintf("(encoded %x)", enc))
}

func (rec *recorder) newAtom(enc []byte, text string) string {
	name := fmt.Sprintf("v%d", len(rec.atomText))
	rec.atoms[string(enc)] = name
	rec.atomText = append(rec.atomText, text)
	return name
}

func (rec *recorder) object(o *object) {
	if old, ok := rec.objs[o.id]; ok {
		if old.kind != o.tkind || old.cap != o.cap {
			panic(notExportable("object %s is a %s in one schedule and a %s (capacity %d vs %d) in another", o.id, old.kind, o.tkind, old.cap, o.cap))
		}
		return
	}
	rec.objs[o.id] = &robj{id: o.id, kind: o.tkind, name: o.label(), cap: o.cap}
}

func notExportable(format string, args ...any) *modelError {
	return modelErrorf("this model cannot be exported to TLA+: "+format+". This usually means a tla object declared as a zero value (var mu tla.Mutex) is first used in an order that depends on the schedule; create it with its constructor (tla.NewMutex, tla.NewVar, ...) before starting goroutines", args...)
}

// node returns the id of the node goroutine p is at, creating it if this is
// the first time the search has seen that history.
func (rec *recorder) node(r *run, p *proc) int {
	rec.procs[p.id] = p.name
	key := nodeKey{p.id, p.hist}
	failed := p.done && r.failure != nil && r.failure.proc == p
	var alts []ralt
	where := ""
	if !p.done {
		where = p.pending.at.location()
		for i := range p.pending.alts {
			a := &p.pending.alts[i]
			ra := ralt{k: a.tk}
			if a.obj != nil {
				rec.object(a.obj)
				ra.o = a.obj.id
			}
			switch a.tk {
			case "store", "send":
				ra.v = rec.atom(a.tv[0])
			case "cas":
				ra.v, ra.w = rec.atom(a.tv[0]), rec.atom(a.tv[1])
			case "wgadd":
				ra.d = a.tv[0].(int)
			case "":
				panic(modelErrorf("internal error: operation %q has no TLA+ kind", a.verb))
			}
			alts = append(alts, ra)
		}
	}
	if n, ok := rec.nodes[key]; ok {
		if n.done != p.done || n.failed != failed || !reflect.DeepEqual(n.alts, alts) {
			panic(notExportable("goroutine %s reaches the same point with different pending operations in different schedules", p.name))
		}
		return n.id
	}
	n := &rnode{id: len(rec.list) + 1, proc: p.id, done: p.done, failed: failed, alts: alts, where: where}
	rec.nodes[key] = n
	rec.list = append(rec.list, n)
	return n.id
}

func (rec *recorder) lookup(p *proc) int {
	n, ok := rec.nodes[nodeKey{p.id, p.hist}]
	if !ok {
		panic(modelErrorf("internal error: goroutine %s is at a point the recorder has not seen", p.name))
	}
	return n.id
}

// effects collects what a goroutine's run did besides moving itself: the
// goroutines it started and the objects it created.
func (rec *recorder) effects(r *run, e *redge) {
	for _, q := range r.newProcs {
		if q.started {
			e.spawns = append(e.spawns, spawnRec{q.id, rec.node(r, q)})
		}
	}
	for _, o := range r.newObjs {
		rec.object(o)
		if o.tkind == "var" {
			e.creates = append(e.creates, createRec{o.id, o.tlit(rec)})
		}
	}
	sort.Slice(e.spawns, func(i, j int) bool { return e.spawns[i].proc < e.spawns[j].proc })
	sort.Slice(e.creates, func(i, j int) bool { return e.creates[i].obj < e.creates[j].obj })
}

func (rec *recorder) initial(r *run) {
	e := &redge{}
	for _, p := range r.procs {
		if p.id == "0" {
			e.to = rec.node(r, p)
		}
	}
	saved := r.newProcs
	var others []*proc
	for _, p := range saved {
		if p.id != "0" {
			others = append(others, p)
		}
	}
	r.newProcs = others
	rec.effects(r, e)
	r.newProcs = saved
	if rec.init != nil && !reflect.DeepEqual(rec.init, e) {
		panic(nondeterminism("the model starts differently in different executions"))
	}
	rec.init = e
}

// stepRec carries one transition's recording across fire.
type stepRec struct {
	rec          *recorder
	fromP, fromQ int
	obsP, obsQ   string
	nv           string
}

func (rec *recorder) begin(r *run, c choice) *stepRec {
	rc := &stepRec{rec: rec, fromP: rec.lookup(c.p), obsP: "-"}
	if c.q != nil {
		rc.fromQ = rec.lookup(c.q)
	}
	return rc
}

// solo translates what the goroutine observed into the key TLA+ will compute
// for the same step.
func (rc *stepRec) solo(r *run, a *alt, obs []byte) {
	rec := rc.rec
	flag := func(n byte) bool { return len(obs) == 1 && obs[0] == n }
	switch a.tk {
	case "load":
		rc.obsP = rec.atomBytes(obs)
	case "update":
		rc.obsP, rc.nv = rec.atom(r.updOld), rec.atomBytes(obs)
	case "cas", "trylock", "onceenter":
		rc.obsP = "F"
		if flag(1) {
			rc.obsP = "T"
		}
	case "recv":
		if flag(0) {
			rc.obsP = "closed"
		} else {
			rc.obsP = rec.atomBytes(obs[:len(obs)-1])
		}
	case "len":
		n, _ := binary.Varint(obs)
		rc.obsP = strconv.FormatInt(n, 10)
	case "send", "close", "unlock", "rwunlock", "runlock", "wgadd":
		if flag(2) {
			rc.obsP = "panic"
		}
	}
}

func (rc *stepRec) after(r *run, p *proc, from, alt int, obs string) {
	rec := rc.rec
	e := &redge{to: rec.node(r, p), halt: r.failure != nil}
	if from == rc.fromP {
		e.nv = rc.nv
	}
	rec.effects(r, e)
	key := edgeKey{from, alt + 1, obs}
	if old, ok := rec.edges[key]; ok {
		if !reflect.DeepEqual(old, e) {
			panic(nondeterminism("goroutine %s did different things after the same operation and result in two executions", p.name))
		}
		return
	}
	rec.edges[key] = e
}

// bad records a state in which an invariant did not hold.
func (rec *recorder) bad(r *run) {
	b := badState{objs: make(map[string]string), nodes: make(map[string]int)}
	sig := ""
	for _, o := range r.objs {
		rec.object(o)
		b.objs[o.id] = o.tlit(rec)
		sig += o.id + "=" + b.objs[o.id] + ";"
	}
	for _, p := range r.procs {
		if p.started {
			b.nodes[p.id] = rec.lookup(p)
			sig += fmt.Sprintf("%s@%d;", p.id, b.nodes[p.id])
		}
	}
	rec.bads[sig] = b
}
