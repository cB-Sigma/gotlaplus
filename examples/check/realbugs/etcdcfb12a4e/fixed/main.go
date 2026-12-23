// etcdcfb12a4e reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/fb12a4e412fee79c8c59277f7e49d5cca5ed901f
//
// The Unsafe methods of the backend's batchTx are called with the
// transaction's mutex already held by the caller. When the number of pending
// writes passed the batch limit, UnsafePut called Commit, and Commit locks
// that mutex itself. The writer that crossed the limit blocked on its own
// lock. The fix splits out an unexported commit that assumes the lock is
// held and calls that from the Unsafe methods.
//
// want: ok
package main

import "sync"

const batchLimit = 1

type batchTx struct {
	sync.Mutex
	pending int
	commits int
}

// UnsafePut must be called with the lock held.
func (t *batchTx) UnsafePut() {
	t.pending++
	if t.pending > batchLimit {
		t.commit()
		t.pending = 0
	}
}

func (t *batchTx) Commit() {
	t.Lock()
	defer t.Unlock()
	t.commit()
}

// commit must be called with the lock held.
func (t *batchTx) commit() {
	t.commits++
}

func main() {
	tx := &batchTx{}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		// The backend's periodic commit.
		tx.Commit()
	}()

	tx.Lock()
	tx.UnsafePut()
	tx.UnsafePut()
	tx.Unlock()
	wg.Wait()
}
