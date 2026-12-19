// Package boltdb377 models a database closed under a running transaction in
// BoltDB.
//
//	Upstream: https://github.com/boltdb/bolt/pull/377
//	Kind:     order violation (Close does not wait for an open transaction)
//
// DB.Close took only the meta lock, which transactions hold just while they
// begin. A write transaction that was already open went on working after
// Close had unmapped the data file underneath it. The fix has Close take the
// writer lock, and the mmap lock, first, so it waits until the open
// transaction has committed or rolled back.
package boltdb377

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs one write transaction against one Close.
func Model(fixed bool) func() {
	return func() {
		rwlock := tla.NewMutex("db.rwlock")
		metalock := tla.NewMutex("db.metalock")
		opened := tla.NewVar("db.opened", true)

		tla.GoNamed("writer", func() {
			// Begin(true)
			rwlock.Lock()
			defer rwlock.Unlock()
			metalock.Lock()
			ok := opened.Load()
			metalock.Unlock()
			if !ok {
				return // ErrDatabaseNotOpen
			}
			// The transaction works on the mapped file, then commits.
			tla.Assert(opened.Load(), "transaction is using a database that Close has unmapped")
		})

		tla.GoNamed("closer", func() {
			if fixed {
				rwlock.Lock()
				defer rwlock.Unlock()
			}
			metalock.Lock()
			opened.Store(false)
			metalock.Unlock()
		})
	}
}
