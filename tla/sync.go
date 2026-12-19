package tla

import "fmt"

// Mutex is the model equivalent of sync.Mutex. The zero value is an unlocked
// mutex; NewMutex gives it a name for traces.
type Mutex struct {
	name string
	c    *mutexCore
}

type mutexCore struct {
	run    *run
	obj    *object
	held   bool
	holder string
}

// NewMutex creates a named mutex.
func NewMutex(name string) *Mutex {
	m := &Mutex{name: name}
	if r := active.Load(); r != nil && !r.inInv {
		m.core(r)
	}
	return m
}

func (m *Mutex) core(r *run) *mutexCore {
	if m.c == nil || m.c.run != r {
		c := &mutexCore{run: r}
		c.obj = r.register("mutex", m.name, func(e *encoder) { e.bool(c.held) }, func() string {
			if c.held {
				return "locked by " + c.holder
			}
			return "unlocked"
		}, func(*recorder) string { return tlaBool(c.held) })
		m.c = c
	}
	return m.c
}

// Lock blocks until the mutex is free, then takes it.
func (m *Mutex) Lock() {
	r := current("Mutex.Lock")
	c := m.core(r)
	r.step("Mutex.Lock", "lock", nil, c.obj, "lock "+c.obj.label(), func() bool { return !c.held }, func() (string, []byte) {
		c.held, c.holder = true, r.cur0().name
		return "lock " + c.obj.label(), nil
	})
}

// TryLock takes the mutex if it is free and reports whether it did.
func (m *Mutex) TryLock() bool {
	r := current("Mutex.TryLock")
	c := m.core(r)
	var got bool
	r.step("Mutex.TryLock", "trylock", nil, c.obj, "try-lock "+c.obj.label(), always, func() (string, []byte) {
		if got = !c.held; got {
			c.held, c.holder = true, r.cur0().name
			return "try-lock " + c.obj.label() + " = true", []byte{1}
		}
		return "try-lock " + c.obj.label() + " = false", []byte{0}
	})
	return got
}

// Unlock releases the mutex. Unlocking an unlocked mutex is reported as a
// violation, as it is a fatal error in Go.
func (m *Mutex) Unlock() {
	r := current("Mutex.Unlock")
	c := m.core(r)
	r.step("Mutex.Unlock", "unlock", nil, c.obj, "unlock "+c.obj.label(), always, func() (string, []byte) {
		if !c.held {
			r.cur0().panicMsg = "unlock of unlocked mutex " + c.obj.label()
			return "unlock " + c.obj.label() + " while unlocked", []byte{2}
		}
		c.held, c.holder = false, ""
		return "unlock " + c.obj.label(), nil
	})
}

// RWMutex is the model equivalent of sync.RWMutex, including its writer
// preference: once a goroutine has called Lock, new readers wait, so a
// goroutine that read-locks twice can deadlock against a writer exactly as it
// does in Go.
type RWMutex struct {
	name string
	c    *rwCore
}

type rwCore struct {
	run     *run
	obj     *object
	readers int
	writer  bool // a writer holds the lock
	pending bool // a writer has announced itself and holds the writer slot
}

// NewRWMutex creates a named read-write mutex.
func NewRWMutex(name string) *RWMutex {
	m := &RWMutex{name: name}
	if r := active.Load(); r != nil && !r.inInv {
		m.core(r)
	}
	return m
}

func (m *RWMutex) core(r *run) *rwCore {
	if m.c == nil || m.c.run != r {
		c := &rwCore{run: r}
		c.obj = r.register("rwmutex", m.name, func(e *encoder) {
			e.int(int64(c.readers))
			e.bool(c.writer)
			e.bool(c.pending)
		}, func() string {
			switch {
			case c.writer:
				return "write-locked"
			case c.pending:
				return fmt.Sprintf("%d readers, writer waiting", c.readers)
			case c.readers > 0:
				return fmt.Sprintf("%d readers", c.readers)
			}
			return "unlocked"
		}, func(*recorder) string {
			return fmt.Sprintf("[readers |-> %d, writer |-> %s, pending |-> %s]", c.readers, tlaBool(c.writer), tlaBool(c.pending))
		})
		m.c = c
	}
	return m.c
}

// Lock takes the lock for writing. It is two steps, as in Go: announce the
// writer (which stops new readers), then wait for current readers to leave.
func (m *RWMutex) Lock() {
	r := current("RWMutex.Lock")
	c := m.core(r)
	label := c.obj.label()
	if !r.step("RWMutex.Lock", "rwannounce", nil, c.obj, "announce writer on "+label, func() bool { return !c.pending }, func() (string, []byte) {
		c.pending = true
		return "write-lock " + label + ": announce, new readers now wait", nil
	}) {
		return
	}
	r.step("RWMutex.Lock", "rwlock", nil, c.obj, "write-lock "+label, func() bool { return c.readers == 0 }, func() (string, []byte) {
		c.writer = true
		return "write-lock " + label, nil
	})
}

// Unlock releases the write lock.
func (m *RWMutex) Unlock() {
	r := current("RWMutex.Unlock")
	c := m.core(r)
	r.step("RWMutex.Unlock", "rwunlock", nil, c.obj, "write-unlock "+c.obj.label(), always, func() (string, []byte) {
		if !c.writer {
			r.cur0().panicMsg = "Unlock of unlocked RWMutex " + c.obj.label()
			return "write-unlock " + c.obj.label() + " while not write-locked", []byte{2}
		}
		c.writer, c.pending = false, false
		return "write-unlock " + c.obj.label(), nil
	})
}

// RLock takes the lock for reading.
func (m *RWMutex) RLock() {
	r := current("RWMutex.RLock")
	c := m.core(r)
	r.step("RWMutex.RLock", "rlock", nil, c.obj, "read-lock "+c.obj.label(), func() bool { return !c.pending }, func() (string, []byte) {
		c.readers++
		return "read-lock " + c.obj.label(), nil
	})
}

// RUnlock releases one read lock.
func (m *RWMutex) RUnlock() {
	r := current("RWMutex.RUnlock")
	c := m.core(r)
	r.step("RWMutex.RUnlock", "runlock", nil, c.obj, "read-unlock "+c.obj.label(), always, func() (string, []byte) {
		if c.readers == 0 {
			r.cur0().panicMsg = "RUnlock of unlocked RWMutex " + c.obj.label()
			return "read-unlock " + c.obj.label() + " with no readers", []byte{2}
		}
		c.readers--
		return "read-unlock " + c.obj.label(), nil
	})
}

// WaitGroup is the model equivalent of sync.WaitGroup.
type WaitGroup struct {
	name string
	c    *wgCore
}

type wgCore struct {
	run *run
	obj *object
	n   int
}

// NewWaitGroup creates a named wait group.
func NewWaitGroup(name string) *WaitGroup {
	w := &WaitGroup{name: name}
	if r := active.Load(); r != nil && !r.inInv {
		w.core(r)
	}
	return w
}

func (w *WaitGroup) core(r *run) *wgCore {
	if w.c == nil || w.c.run != r {
		c := &wgCore{run: r}
		c.obj = r.register("waitgroup", w.name, func(e *encoder) { e.int(int64(c.n)) }, func() string { return fmt.Sprint(c.n) },
			func(*recorder) string { return fmt.Sprint(c.n) })
		w.c = c
	}
	return w.c
}

// Add adds delta to the counter. A negative counter panics, as in Go.
func (w *WaitGroup) Add(delta int) {
	r := current("WaitGroup.Add")
	c := w.core(r)
	r.step("WaitGroup.Add", "wgadd", []any{delta}, c.obj, fmt.Sprintf("add %d to %s", delta, c.obj.label()), always, func() (string, []byte) {
		c.n += delta
		if c.n < 0 {
			r.cur0().panicMsg = "negative WaitGroup counter on " + c.obj.label()
			return c.run.say("%s.Add(%d) = %d", c.obj.label(), delta, c.n), []byte{2}
		}
		return c.run.say("%s.Add(%d) = %d", c.obj.label(), delta, c.n), nil
	})
}

// Done decrements the counter.
func (w *WaitGroup) Done() {
	r := current("WaitGroup.Done")
	c := w.core(r)
	r.step("WaitGroup.Done", "wgadd", []any{-1}, c.obj, "done on "+c.obj.label(), always, func() (string, []byte) {
		c.n--
		if c.n < 0 {
			r.cur0().panicMsg = "negative WaitGroup counter on " + c.obj.label()
			return c.run.say("%s.Done() = %d", c.obj.label(), c.n), []byte{2}
		}
		return c.run.say("%s.Done() = %d", c.obj.label(), c.n), nil
	})
}

// Wait blocks until the counter is zero.
func (w *WaitGroup) Wait() {
	r := current("WaitGroup.Wait")
	c := w.core(r)
	r.step("WaitGroup.Wait", "wgwait", nil, c.obj, "wait for "+c.obj.label(), func() bool { return c.n == 0 }, func() (string, []byte) {
		return c.obj.label() + ".Wait() returns", nil
	})
}

// Go starts f in a new model goroutine and tracks it in the group, like
// sync.WaitGroup.Go.
func (w *WaitGroup) Go(f func()) {
	w.Add(1)
	Go(func() {
		defer w.Done()
		f()
	})
}

// Once is the model equivalent of sync.Once.
type Once struct {
	name string
	c    *onceCore
}

type onceCore struct {
	run     *run
	obj     *object
	done    bool
	running bool
}

// NewOnce creates a named Once.
func NewOnce(name string) *Once {
	o := &Once{name: name}
	if r := active.Load(); r != nil && !r.inInv {
		o.core(r)
	}
	return o
}

func (o *Once) core(r *run) *onceCore {
	if o.c == nil || o.c.run != r {
		c := &onceCore{run: r}
		c.obj = r.register("once", o.name, func(e *encoder) { e.bool(c.done); e.bool(c.running) }, func() string {
			switch {
			case c.done:
				return "done"
			case c.running:
				return "running"
			}
			return "not run"
		}, func(*recorder) string {
			return fmt.Sprintf("[done |-> %s, running |-> %s]", tlaBool(c.done), tlaBool(c.running))
		})
		o.c = c
	}
	return o.c
}

// Do calls f if no call to Do has run it yet; concurrent callers wait until
// it has returned.
func (o *Once) Do(f func()) {
	r := current("Once.Do")
	c := o.core(r)
	var mine bool
	if !r.step("Once.Do", "onceenter", nil, c.obj, "enter "+c.obj.label(), func() bool { return !c.running }, func() (string, []byte) {
		if c.done {
			return c.obj.label() + ".Do: already done", []byte{0}
		}
		c.running, mine = true, true
		return c.obj.label() + ".Do: running the function", []byte{1}
	}) || !mine {
		return
	}
	defer r.step("Once.Do", "oncefinish", nil, c.obj, "finish "+c.obj.label(), always, func() (string, []byte) {
		c.running, c.done = false, true
		return c.obj.label() + ".Do: finished", nil
	})
	f()
}

// RLocker returns a Locker whose Lock and Unlock call rw.RLock and
// rw.RUnlock, like sync.RWMutex.RLocker.
func (rw *RWMutex) RLocker() Locker { return (*rlocker)(rw) }

type rlocker RWMutex

func (r *rlocker) Lock()   { (*RWMutex)(r).RLock() }
func (r *rlocker) Unlock() { (*RWMutex)(r).RUnlock() }
