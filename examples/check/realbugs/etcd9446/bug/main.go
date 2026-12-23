// etcd9446 reproduces a data race that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/9446
//
// Readers go through the backend's read transaction and hold its mutex while
// they look things up in its buffer. Defrag committed the batch transaction,
// which takes that mutex only for the duration of the commit, and then went
// on to swap the database file and reset the read transaction with the mutex
// released. A range request arriving in between read the buffer while defrag
// was clearing it.
//
// want: data race
package main

import "sync"

type readTx struct {
	mu  sync.RWMutex
	buf []string
}

func (rt *readTx) reset() {
	rt.buf = nil
}

func (rt *readTx) UnsafeRange() int {
	return len(rt.buf)
}

type backend struct {
	mu     sync.RWMutex
	readTx *readTx
}

// commit ends the batch transaction and starts a new one.
func (b *backend) commit() {
	b.readTx.mu.Lock()
	b.unsafeCommit()
	b.readTx.mu.Unlock()
}

func (b *backend) unsafeCommit() {
	b.readTx.buf = nil
}

func (b *backend) defrag() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.commit()

	// The data is copied into a new database file here.

	b.readTx.reset()
}

func main() {
	b := &backend{readTx: &readTx{buf: []string{"k"}}}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		b.defrag()
	}()
	go func() {
		// A range request.
		defer wg.Done()
		b.readTx.mu.RLock()
		_ = b.readTx.UnsafeRange()
		b.readTx.mu.RUnlock()
	}()
	wg.Wait()
}
