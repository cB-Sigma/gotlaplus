package tla

import (
	"bytes"
)

// Var is a variable shared between model goroutines. Every Load, Store,
// Update and CompareAndSwap is a single atomic step and a point where the
// checker may switch goroutines, so a read followed by a write can be
// interleaved exactly like an unsynchronised read-modify-write in real code.
//
// Values have value semantics: Load returns a copy and Store keeps a copy, so
// mutating a slice or map you loaded does not change the model's state.
type Var[T any] struct {
	name string
	init T
	c    *varCore[T]
}

type varCore[T any] struct {
	run *run
	obj *object
	v   T
}

// NewVar creates a shared variable. The name appears in traces.
func NewVar[T any](name string, initial T) *Var[T] {
	v := &Var[T]{name: name, init: initial}
	if r := active.Load(); r != nil && !r.inInv {
		v.core(r)
	}
	return v
}

func (v *Var[T]) core(r *run) *varCore[T] {
	if v.c == nil || v.c.run != r {
		c := &varCore[T]{run: r, v: deepCopy(v.init)}
		c.obj = r.register("var", v.name, func(e *encoder) { e.any(c.v) }, func() string { return show(c.v) },
			func(rec *recorder) string { return rec.quote(rec.atom(c.v)) })
		v.c = c
	}
	return v.c
}

// Load reads the variable. Inside an invariant it reads without scheduling.
func (v *Var[T]) Load() T {
	r := current("Var.Load")
	c := v.core(r)
	if r.inInv {
		return deepCopy(c.v)
	}
	var out T
	r.step("Var.Load", "load", nil, c.obj, "load "+c.obj.label(), always, func() (string, []byte) {
		out = deepCopy(c.v)
		return c.run.say("load %s = %s", c.obj.label(), lazy(out)), encodeOne(out)
	})
	return out
}

// Store writes the variable.
func (v *Var[T]) Store(x T) {
	r := current("Var.Store")
	c := v.core(r)
	x = deepCopy(x)
	r.step("Var.Store", "store", []any{x}, c.obj, "store "+c.obj.label(), always, func() (string, []byte) {
		c.v = x
		return c.run.say("store %s = %s", c.obj.label(), lazy(x)), nil
	})
}

// Update replaces the value with f(value) in one atomic step, like an atomic
// add, and returns the new value. f must be a pure function of its argument,
// and the argument must not escape: the caller has observed the new value
// only. To act on the old value, use Load then Store, or CompareAndSwap.
func (v *Var[T]) Update(f func(T) T) T {
	r := current("Var.Update")
	c := v.core(r)
	var out T
	r.step("Var.Update", "update", nil, c.obj, "update "+c.obj.label(), always, func() (string, []byte) {
		old := c.v
		r.updOld = old
		c.v = deepCopy(f(deepCopy(old)))
		out = deepCopy(c.v)
		return c.run.say("update %s: %s -> %s", c.obj.label(), lazy(old), lazy(out)), encodeOne(out)
	})
	return out
}

// CompareAndSwap stores new if the current value deeply equals old, in one
// atomic step, and reports whether it did.
func (v *Var[T]) CompareAndSwap(old, new T) bool {
	r := current("Var.CompareAndSwap")
	c := v.core(r)
	new = deepCopy(new)
	want := encodeOne(old)
	var swapped bool
	r.step("Var.CompareAndSwap", "cas", []any{old, new}, c.obj, "compare-and-swap "+c.obj.label(), always, func() (string, []byte) {
		swapped = bytes.Equal(encodeOne(c.v), want)
		if swapped {
			c.v = new
			return c.run.say("compare-and-swap %s: %s -> %s", c.obj.label(), lazy(old), lazy(new)), []byte{1}
		}
		return c.run.say("compare-and-swap %s failed: is %s, expected %s", c.obj.label(), lazy(c.v), lazy(old)), []byte{0}
	})
	return swapped
}
