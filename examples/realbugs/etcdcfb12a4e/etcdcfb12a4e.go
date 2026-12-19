// Package etcdcfb12a4e models a self-deadlock in etcd's backend batch
// transaction.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/fb12a4e412fee79c8c59277f7e49d5cca5ed901f
//	Kind:     deadlock (a mutex locked twice by the same goroutine)
//
// The Unsafe methods of batchTx are called with the transaction's mutex
// already held by the caller. When the number of pending writes passed the
// batch limit, UnsafePut and UnsafeDelete called Commit, and Commit locks
// that mutex itself. The writer that crossed the limit blocked on its own
// lock. The fix splits out an unexported commit that assumes the lock is
// held and calls that from the Unsafe methods.
package etcdcfb12a4e

import "github.com/cB-Sigma/gotlaplus/tla"

const batchLimit = 1

// Model is one writer that puts two keys, enough to pass the batch limit,
// next to the backend's periodic commit.
func Model(fixed bool) func() {
	return func() {
		mu := tla.NewMutex("batchTx")
		pending := tla.NewVar("pending", 0)
		commits := tla.NewVar("commits", 0)

		commit := func() {
			commits.Update(func(n int) int { return n + 1 })
		}
		Commit := func() {
			mu.Lock()
			defer mu.Unlock()
			commit()
		}
		unsafePut := func() {
			n := pending.Load() + 1
			pending.Store(n)
			if n > batchLimit {
				if fixed {
					commit()
				} else {
					Commit()
				}
				pending.Store(0)
			}
		}

		tla.GoNamed("backend run", Commit)

		mu.Lock()
		unsafePut()
		unsafePut()
		mu.Unlock()
	}
}
