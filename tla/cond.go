package tla

import (
	"fmt"
	"sort"
	"strings"
)

// Locker is what a Cond waits with: a Mutex, or either side of an RWMutex.
type Locker interface {
	Lock()
	Unlock()
}

// Cond is the model equivalent of sync.Cond. Signal may wake any one of the
// waiting goroutines, which is all sync.Cond promises, so every choice is
// explored. There are no spurious wakeups, as in Go.
type Cond struct {
	L    Locker
	name string
	c    *condCore
}

type condCore struct {
	run     *run
	obj     *object
	waiting []*proc
	woken   map[*proc]bool
}

// NewCond creates a named condition variable that waits with l.
func NewCond(name string, l Locker) *Cond {
	cv := &Cond{L: l, name: name}
	if r := active.Load(); r != nil && !r.inInv {
		cv.core(r)
	}
	return cv
}

func (cv *Cond) core(r *run) *condCore {
	if cv.c == nil || cv.c.run != r {
		c := &condCore{run: r, woken: make(map[*proc]bool)}
		c.obj = r.register("cond", cv.name, func(e *encoder) {
			ids := make([]string, 0, len(c.waiting)+len(c.woken))
			for _, p := range c.waiting {
				ids = append(ids, "w"+p.id)
			}
			for p := range c.woken {
				ids = append(ids, "s"+p.id)
			}
			sort.Strings(ids)
			e.uint(uint64(len(ids)))
			for _, id := range ids {
				e.string(id)
			}
		}, func() string {
			if len(c.waiting) == 0 {
				return "no waiters"
			}
			names := make([]string, len(c.waiting))
			for i, p := range c.waiting {
				names[i] = p.name
			}
			sort.Strings(names)
			return fmt.Sprintf("waiting: %v", names)
		}, func(rec *recorder) string {
			var waiting, woken []string
			for _, p := range c.waiting {
				waiting = append(waiting, rec.quote(p.id))
			}
			for p := range c.woken {
				woken = append(woken, rec.quote(p.id))
			}
			sort.Strings(waiting)
			sort.Strings(woken)
			return fmt.Sprintf("[waiting |-> {%s}, woken |-> {%s}]", strings.Join(waiting, ", "), strings.Join(woken, ", "))
		})
		cv.c = c
	}
	return cv.c
}

// Wait atomically unlocks L and suspends the goroutine; once woken by Signal
// or Broadcast it locks L again and returns.
func (cv *Cond) Wait() {
	r := current("Cond.Wait")
	c := cv.core(r)
	label := c.obj.label()
	if cv.L == nil {
		panic(modelErrorf("tla.Cond %s has no Locker; create it with tla.NewCond(name, &mu)", label))
	}
	// Go unlocks and enqueues atomically with respect to Signal: a Signal
	// after Wait has begun cannot be missed. Enqueue first, then unlock, with
	// the enqueue step carrying the atomicity.
	var me *proc
	if !r.step("Cond.Wait", "condjoin", nil, c.obj, "wait on "+label, always, func() (string, []byte) {
		me = r.cur0()
		c.waiting = append(c.waiting, me)
		return "wait on " + label + ": join the waiters", nil
	}) {
		return
	}
	cv.L.Unlock()
	if !r.step("Cond.Wait", "condwoken", nil, c.obj, "be woken on "+label, func() bool { return c.woken[me] }, func() (string, []byte) {
		delete(c.woken, me)
		return "woken on " + label, nil
	}) {
		return
	}
	cv.L.Lock()
}

func (c *condCore) wake(k int) *proc {
	p := c.waiting[k]
	c.waiting = append(append([]*proc(nil), c.waiting[:k]...), c.waiting[k+1:]...)
	c.woken[p] = true
	return p
}

// Signal wakes one waiting goroutine, if there is one.
func (cv *Cond) Signal() {
	r := current("Cond.Signal")
	c := cv.core(r)
	label := c.obj.label()
	// Variants are numbered over the waiters in canonical order so that the
	// same index means the same goroutine in every execution.
	ordered := func() []int {
		idx := make([]int, len(c.waiting))
		for i := range idx {
			idx[i] = i
		}
		sort.Slice(idx, func(a, b int) bool { return c.waiting[idx[a]].id < c.waiting[idx[b]].id })
		return idx
	}
	r.do("Cond.Signal", &op{at: r.here(), alts: []alt{{
		obj: c.obj, verb: "signal " + label, ready: always, tk: "signal",
		variantOf: func(target string) int {
			for k, i := range ordered() {
				if c.waiting[i].id == target {
					return k
				}
			}
			if target == "-" && len(c.waiting) == 0 {
				return 0
			}
			return -1
		},
		variants: func() int { return len(c.waiting) },
		fireN: func(k int) (string, []byte) {
			if len(c.waiting) == 0 {
				return "signal " + label + ": nobody waiting", nil
			}
			p := c.wake(ordered()[k])
			return "signal " + label + ": wake " + p.name, nil
		},
	}}})
}

// Broadcast wakes every waiting goroutine.
func (cv *Cond) Broadcast() {
	r := current("Cond.Broadcast")
	c := cv.core(r)
	r.step("Cond.Broadcast", "broadcast", nil, c.obj, "broadcast "+c.obj.label(), always, func() (string, []byte) {
		n := len(c.waiting)
		for len(c.waiting) > 0 {
			c.wake(0)
		}
		return c.run.say("broadcast %s: wake %d", c.obj.label(), n), nil
	})
}
