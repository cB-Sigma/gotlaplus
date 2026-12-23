// cockroach13755 reproduces a goroutine leak that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/13755
//
// database/sql starts a goroutine for every query result that waits for the
// result's context to be cancelled, and closing the rows is what cancels it.
// A schema change test returned early with an error when the columns were
// not the expected ones, and on that path it never closed the rows, so the
// goroutine stayed behind.
// The fix closes the rows before returning the error.
//
// want: ok
package main

import (
	"context"
	"errors"
	"math/rand"
	"sync"
)

type Rows struct {
	closemu sync.Mutex
	closed  bool
	ctx     context.Context
	cancel  context.CancelFunc
}

func Query() *Rows {
	rows := &Rows{}
	rows.ctx, rows.cancel = context.WithCancel(context.Background())
	go rows.awaitDone()
	return rows
}

func (rs *Rows) awaitDone() {
	<-rs.ctx.Done()
	rs.Close()
}

func (rs *Rows) Close() {
	rs.closemu.Lock()
	defer rs.closemu.Unlock()
	if rs.closed {
		return
	}
	rs.closed = true
	rs.cancel()
}

func checkColumns() error {
	rows := Query()
	// The schema change may or may not have taken effect yet.
	if columnsMatch := rand.Intn(2) == 0; !columnsMatch {
		rows.Close()
		return errors.New("incorrect columns")
	}
	rows.Close()
	return nil
}

func main() {
	_ = checkColumns()
}
