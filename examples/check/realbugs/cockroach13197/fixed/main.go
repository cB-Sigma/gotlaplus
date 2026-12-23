// cockroach13197 reproduces a goroutine leak that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/13197
//
// Since Go 1.8, database/sql starts a goroutine for every transaction that
// waits for the transaction's context to be cancelled, and Commit or
// Rollback is what cancels it. A few tests began a transaction and returned
// without finishing it, so that goroutine stayed behind and the leak checker
// failed the test.
// The fix adds the missing Rollback calls.
//
// want: ok
package main

import "context"

type Tx struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func Begin() *Tx {
	tx := &Tx{}
	tx.ctx, tx.cancel = context.WithCancel(context.Background())
	go tx.awaitDone()
	return tx
}

func (tx *Tx) awaitDone() {
	<-tx.ctx.Done()
}

func (tx *Tx) Exec(query string) {}

func (tx *Tx) Rollback() {
	tx.cancel()
}

func main() {
	tx := Begin()
	tx.Exec("SELECT 1")
	tx.Rollback()
}
