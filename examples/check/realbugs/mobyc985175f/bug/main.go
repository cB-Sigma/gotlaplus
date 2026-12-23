// mobyc985175f reproduces an atomicity violation that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/985175fd8f8f662d5067bd62a89330e9a437375c
//
// The named locker keeps one mutex per name and deletes it from its map when
// a holder unlocks and nobody else is waiting. The waiter count was an
// unsigned atomic, and dec read it without synchronisation and then added the
// two's complement of that reading, which takes off however many waiters it
// saw rather than one. With a second goroutine waiting the count dropped to
// zero, the first Unlock deleted the entry, and the second Unlock could not
// find its lock.
//
// want: data race
package main

import (
	"sync"
	"sync/atomic"
)

type lockCtr struct {
	mu      sync.Mutex
	waiters int32
}

func (l *lockCtr) inc() { atomic.AddInt32(&l.waiters, 1) }

// dec reads the count without synchronisation and takes that many off.
// Upstream the count was a uint32 and the delta was ^(l.waiters - 1), which
// is the two's complement of the reading, that is -l.waiters.
func (l *lockCtr) dec()         { atomic.AddInt32(&l.waiters, -l.waiters) }
func (l *lockCtr) count() int32 { return atomic.LoadInt32(&l.waiters) }
func (l *lockCtr) Lock()        { l.mu.Lock() }
func (l *lockCtr) Unlock()      { l.mu.Unlock() }

type Locker struct {
	mu    sync.Mutex
	locks map[string]*lockCtr
}

func (l *Locker) Lock(name string) {
	l.mu.Lock()
	nameLock, exists := l.locks[name]
	if !exists {
		nameLock = &lockCtr{}
		l.locks[name] = nameLock
	}
	// Count this goroutine as waiting before the map lock is released.
	nameLock.inc()
	l.mu.Unlock()

	nameLock.Lock()
	// Now it holds the lock and no longer waits for it.
	nameLock.dec()
}

func (l *Locker) Unlock(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	nameLock, exists := l.locks[name]
	if !exists {
		panic("no such lock")
	}
	if nameLock.count() == 0 {
		delete(l.locks, name)
	}
	nameLock.Unlock()
}

func main() {
	l := &Locker{locks: make(map[string]*lockCtr)}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l.Lock("test")
			l.Unlock("test")
		}()
	}
	wg.Wait()
}
