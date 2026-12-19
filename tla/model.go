package tla

import "fmt"

// Go starts f in a new model goroutine, like the go statement. The goroutine
// is named g1, g2, ... (g1.1 for a goroutine started by g1) in traces.
func Go(f func()) { GoNamed("", f) }

// GoNamed is Go with a name for the goroutine in traces.
func GoNamed(name string, f func()) {
	r := current("Go")
	if r.inInv {
		panic(modelErrorf("tla.Go cannot be used inside an invariant"))
	}
	if f == nil {
		panic(modelErrorf("tla.Go: nil function"))
	}
	p := r.cur
	if p == nil || (r.checkID && goid() != p.goid) {
		r.stray("tla.Go", r.here())
	}
	if r.aborting || p.exiting {
		return
	}
	r.spawn(name, f)
}

// Invariant registers a property that must hold in every reachable state from
// now on. fn reads state with Load and Len; it must not change anything.
func Invariant(name string, fn func() bool) {
	r := current("Invariant")
	if r.inInv {
		panic(modelErrorf("tla.Invariant cannot be used inside an invariant"))
	}
	if r.aborting {
		return
	}
	r.invs = append(r.invs, invariant{name: name, fn: fn})
}

// Assert fails the check with the given message if cond is false. Use it for
// properties of a single point in the model, such as the final result after
// wg.Wait().
func Assert(cond bool, format string, args ...any) {
	if cond {
		return
	}
	r := current("Assert")
	msg := fmt.Sprintf(format, args...)
	if r.inInv {
		panic(modelErrorf("assertion failed inside an invariant: %s", msg))
	}
	p := r.cur
	if r.aborting || p == nil || p.exiting {
		return
	}
	if r.failure == nil {
		r.failure = &failure{kind: AssertionFailed, msg: msg, at: r.here(), proc: p}
	}
	p.exiting = true
	panic(unwind{})
}

// Choose returns one of the options; the checker explores every one. Use it
// for anything the environment decides: which request arrives, whether a
// message is lost, whether a timeout fires.
func Choose[T any](options ...T) T {
	r := current("Choose")
	if len(options) == 0 {
		panic(modelErrorf("tla.Choose needs at least one option"))
	}
	o := &op{at: r.here(), alts: make([]alt, len(options))}
	for i := range options {
		o.alts[i] = alt{verb: "choose", tk: "choose", ready: always, fire: func() (string, []byte) {
			return r.say("choose %v", lazy(options[i])), encodeOne(i)
		}}
	}
	i, ok := r.do("Choose", o)
	if !ok {
		var zero T
		return zero
	}
	return options[i]
}

// Yield is a scheduling point with no effect: other goroutines may run here.
// The label appears in traces. Use it to mark a boundary inside work that is
// not atomic in the system being modelled.
func Yield(label string) {
	r := current("Yield")
	r.do("Yield", &op{at: r.here(), alts: []alt{{verb: label, tk: "yield", ready: always, fire: func() (string, []byte) { return label, nil }}}})
}
