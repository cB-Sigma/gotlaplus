package tla

import (
	"fmt"
	"iter"
	"strings"
)

// Chan is the model equivalent of a Go channel. Capacity 0 is unbuffered: a
// send and a receive happen together as one step.
type Chan[T any] struct {
	name string
	cap  int
	c    *chanCore
}

type chanCore struct {
	run    *run
	obj    *object
	cap    int
	buf    []any
	closed bool
}

// NewChan creates a channel, like make(chan T, capacity). The name appears in
// traces.
func NewChan[T any](name string, capacity int) *Chan[T] {
	if capacity < 0 {
		panic("tla: NewChan: negative capacity")
	}
	ch := &Chan[T]{name: name, cap: capacity}
	if r := active.Load(); r != nil && !r.inInv {
		ch.core(r)
	}
	return ch
}

func (ch *Chan[T]) core(r *run) *chanCore {
	if ch == nil {
		panic(modelErrorf("nil *tla.Chan: nil channels are not supported; create channels with tla.NewChan"))
	}
	if ch.c == nil || ch.c.run != r {
		c := &chanCore{run: r, cap: ch.cap}
		c.obj = r.register("chan", ch.name, func(e *encoder) {
			e.bool(c.closed)
			e.uint(uint64(len(c.buf)))
			for _, v := range c.buf {
				e.any(v)
			}
		}, func() string {
			parts := make([]string, len(c.buf))
			for i, v := range c.buf {
				parts[i] = show(v)
			}
			s := "[" + strings.Join(parts, " ") + "]"
			if c.closed {
				s += " closed"
			}
			return s
		}, func(rec *recorder) string {
			parts := make([]string, len(c.buf))
			for i, v := range c.buf {
				parts[i] = rec.quote(rec.atom(v))
			}
			return fmt.Sprintf("[buf |-> <<%s>>, closed |-> %s]", strings.Join(parts, ", "), tlaBool(c.closed))
		})
		c.obj.cap = c.cap
		ch.c = c
	}
	return ch.c
}

func (c *chanCore) sendAlt(v any) alt {
	return alt{
		obj: c.obj, verb: "send to " + c.obj.label(), send: c, sendVal: v, tk: "send", tv: []any{v},
		// Only reached for buffered or closed channels; an open unbuffered
		// send is matched with a receiver by the scheduler.
		ready: func() bool { return c.closed || len(c.buf) < c.cap },
		fire: func() (string, []byte) {
			if c.closed {
				c.run.cur0().panicMsg = "send on closed channel " + c.obj.label()
				return c.run.say("send %s <- %s on a closed channel", c.obj.label(), lazy(v)), []byte{2}
			}
			c.buf = append(c.buf, v)
			return c.run.say("send %s <- %s", c.obj.label(), lazy(v)), nil
		},
	}
}

func (c *chanCore) recvAlt(deliver func(v any, ok bool)) alt {
	return alt{
		obj: c.obj, verb: "receive from " + c.obj.label(), recv: c, deliver: deliver, tk: "recv",
		ready: func() bool { return len(c.buf) > 0 || c.closed },
		fire: func() (string, []byte) {
			if len(c.buf) > 0 {
				v := c.buf[0]
				c.buf = append([]any(nil), c.buf[1:]...)
				deliver(v, true)
				return c.run.say("receive %s -> %s", c.obj.label(), lazy(v)), append(encodeOne(v), 1)
			}
			deliver(nil, false)
			return c.run.say("receive %s -> closed", c.obj.label()), []byte{0}
		},
	}
}

// Send sends v, like ch <- v. Sending on a closed channel panics, which the
// checker reports as a violation.
func (ch *Chan[T]) Send(v T) {
	r := current("Chan.Send")
	c := ch.core(r)
	r.do("Chan.Send", &op{at: r.here(), alts: []alt{c.sendAlt(any(deepCopy(v)))}})
}

// Recv receives a value, like v, ok := <-ch. ok is false once the channel is
// closed and drained.
func (ch *Chan[T]) Recv() (v T, ok bool) {
	r := current("Chan.Recv")
	c := ch.core(r)
	r.do("Chan.Recv", &op{at: r.here(), alts: []alt{c.recvAlt(func(x any, got bool) {
		if got {
			v, _ = x.(T)
			ok = true
		}
	})}})
	return v, ok
}

// Close closes the channel. Closing twice panics, as in Go.
func (ch *Chan[T]) Close() {
	r := current("Chan.Close")
	c := ch.core(r)
	r.step("Chan.Close", "close", nil, c.obj, "close "+c.obj.label(), always, func() (string, []byte) {
		if c.closed {
			r.cur0().panicMsg = "close of closed channel " + c.obj.label()
			return "close " + c.obj.label() + " again", []byte{2}
		}
		c.closed = true
		return "close " + c.obj.label(), nil
	})
}

// Len reports the number of buffered values. Inside an invariant it reads
// without scheduling; elsewhere it is a step, like any other observation of
// shared state.
func (ch *Chan[T]) Len() int {
	r := current("Chan.Len")
	c := ch.core(r)
	if r.inInv {
		return len(c.buf)
	}
	var n int
	r.step("Chan.Len", "len", nil, c.obj, "len "+c.obj.label(), always, func() (string, []byte) {
		n = len(c.buf)
		return c.run.say("len %s = %d", c.obj.label(), n), encodeOne(n)
	})
	return n
}

// Cap reports the channel's capacity.
func (ch *Chan[T]) Cap() int { return ch.cap }

// All ranges over received values until the channel is closed, like
// for v := range ch.
func (ch *Chan[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		for {
			v, ok := ch.Recv()
			if !ok || !yield(v) {
				return
			}
		}
	}
}

// Case is one arm of a Select.
type Case struct {
	build func(r *run) alt
	body  func()
}

// OnRecv is a select case that receives from the channel, like
// case v, ok := <-ch. then may be nil.
func (ch *Chan[T]) OnRecv(then func(v T, ok bool)) Case {
	var v T
	var ok bool
	return Case{
		build: func(r *run) alt {
			return ch.core(r).recvAlt(func(x any, got bool) {
				if got {
					v, _ = x.(T)
					ok = true
				}
			})
		},
		body: func() {
			if then != nil {
				then(v, ok)
			}
		},
	}
}

// OnSend is a select case that sends v, like case ch <- v. then may be nil.
func (ch *Chan[T]) OnSend(v T, then func()) Case {
	return Case{
		build: func(r *run) alt { return ch.core(r).sendAlt(any(deepCopy(v))) },
		body: func() {
			if then != nil {
				then()
			}
		},
	}
}

// Default is a select's default case: it runs only when no other case can
// proceed. then may be nil.
func Default(then func()) Case {
	return Case{
		build: func(r *run) alt {
			return alt{verb: "select default", def: true, tk: "default", fire: func() (string, []byte) { return "select: default", nil }}
		},
		body: func() {
			if then != nil {
				then()
			}
		},
	}
}

// Select waits until one of the cases can proceed, like a select statement,
// runs that case's function and returns its index. When several cases are
// ready the checker explores each of them.
func Select(cases ...Case) int {
	r := current("Select")
	if len(cases) == 0 {
		panic(modelErrorf("tla.Select needs at least one case"))
	}
	o := &op{at: r.here(), alts: make([]alt, len(cases))}
	defaults := 0
	for i, c := range cases {
		if c.build == nil {
			panic(modelErrorf("tla.Select: case %d is a zero Case; build cases with OnRecv, OnSend or Default", i))
		}
		o.alts[i] = c.build(r)
		if o.alts[i].def {
			defaults++
		}
	}
	if defaults > 1 {
		panic(modelErrorf("tla.Select: more than one Default case"))
	}
	i, ok := r.do("Select", o)
	if !ok {
		return -1
	}
	cases[i].body()
	return i
}
