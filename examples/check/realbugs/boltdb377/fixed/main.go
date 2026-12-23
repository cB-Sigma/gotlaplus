// boltdb377 reproduces a data race that was fixed in BoltDB.
//
// Upstream: https://github.com/boltdb/bolt/pull/377
//
// DB.Close took only the meta lock, which transactions hold just while they
// begin. A write transaction that was already open went on working after
// Close had unmapped the data file underneath it. The fix has Close take the
// writer lock first, so it waits until the open transaction has finished.
//
// want: ok
package main

import (
	"errors"
	"sync"
)

var ErrDatabaseNotOpen = errors.New("database not open")

type DB struct {
	rwlock   sync.Mutex // allows only one writer at a time
	metalock sync.Mutex // protects opened
	opened   bool
	data     []byte // the mapped file
}

type Tx struct {
	db *DB
}

func (db *DB) Begin() (*Tx, error) {
	db.rwlock.Lock()
	db.metalock.Lock()
	defer db.metalock.Unlock()
	if !db.opened {
		db.rwlock.Unlock()
		return nil, ErrDatabaseNotOpen
	}
	return &Tx{db: db}, nil
}

func (tx *Tx) Commit() {
	// The transaction works on the mapped file, then releases the writer.
	if tx.db.data != nil {
		tx.db.data[0]++
	}
	tx.db.rwlock.Unlock()
}

func (db *DB) Close() {
	db.rwlock.Lock()
	defer db.rwlock.Unlock()
	db.metalock.Lock()
	defer db.metalock.Unlock()
	db.opened = false
	db.data = nil // munmap
}

func main() {
	db := &DB{opened: true, data: make([]byte, 1)}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		tx, err := db.Begin()
		if err != nil {
			return
		}
		tx.Commit()
	}()
	db.Close()
	wg.Wait()
}
