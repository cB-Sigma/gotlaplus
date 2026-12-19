// Package ringbuffer checks a fixed-size queue against a plain slice. There
// are no goroutines here: the checker picks which method to call next and
// with what argument, and tries every sequence of calls up to a length.
//
// The bug is the kind a few hand-written cases miss: Len is computed from the
// read and write positions, and it is wrong once the write position has
// wrapped around past the read position.
package ringbuffer

import "github.com/cB-Sigma/gotlaplus/tla"

// Ring is a queue of at most len(buf)-1 ints.
type Ring struct {
	buf        []int
	head, tail int
	fixed      bool
}

func New(size int, fixed bool) *Ring { return &Ring{buf: make([]int, size+1), fixed: fixed} }

func (r *Ring) Len() int {
	if r.fixed {
		return (r.tail - r.head + len(r.buf)) % len(r.buf)
	}
	return r.tail - r.head // wrong after tail wraps
}

func (r *Ring) Push(v int) bool {
	if (r.tail+1)%len(r.buf) == r.head {
		return false
	}
	r.buf[r.tail] = v
	r.tail = (r.tail + 1) % len(r.buf)
	return true
}

func (r *Ring) Pop() (int, bool) {
	if r.head == r.tail {
		return 0, false
	}
	v := r.buf[r.head]
	r.head = (r.head + 1) % len(r.buf)
	return v, true
}

// Model calls Push and Pop in every order, up to calls calls, and compares
// the ring with a slice after each one.
func Model(fixed bool, calls int) func() {
	return func() {
		ring := New(2, fixed)
		var want []int
		for i := 0; i < calls; i++ {
			if tla.Choose("push", "pop") == "push" {
				v := tla.Choose(1, 2)
				ok := ring.Push(v)
				tla.Assert(ok == (len(want) < 2), "Push(%d) returned %v with %d queued", v, ok, len(want))
				if ok {
					want = append(want, v)
				}
			} else {
				got, ok := ring.Pop()
				tla.Assert(ok == (len(want) > 0), "Pop returned ok=%v with %d queued", ok, len(want))
				if ok {
					tla.Assert(got == want[0], "Pop returned %d, want %d", got, want[0])
					want = want[1:]
				}
			}
			tla.Assert(ring.Len() == len(want), "Len is %d with %d queued", ring.Len(), len(want))
		}
	}
}
