// Package etcd9446 models a data race during defragmentation fixed in etcd.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/9446
//	Kind:     data race (read buffer reset outside the lock its readers hold)
//
// Readers go through the backend's read transaction and hold its mutex while
// they look things up in its buffer. Defrag committed the batch transaction,
// which takes that mutex only for the duration of the commit, and then went
// on to swap the database file and reset the read transaction with the mutex
// released. A range request arriving in between read the buffer while defrag
// was clearing it. The fix takes the read transaction's mutex at the start
// of defrag and keeps it until defrag returns.
package etcd9446

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model runs one defrag next to one range request. With fixed true defrag
// holds the read transaction's lock throughout.
func Model(fixed bool) func() {
	return func() {
		readBuf := race.New("readTx.buf")
		backendMu := tla.NewMutex("backend.mu")
		readTxMu := tla.NewRWMutex("readTx.mu")

		var wg tla.WaitGroup
		wg.Go(func() { // defrag
			backendMu.Lock()
			defer backendMu.Unlock()

			if fixed {
				readTxMu.Lock()
				defer readTxMu.Unlock()
				readBuf.Write() // unsafeCommit resets the read buffer
			} else {
				// commit locks the read transaction only while it runs.
				readTxMu.Lock()
				readBuf.Write()
				readTxMu.Unlock()
			}

			tla.Yield("copy the data into a new database file")

			readBuf.Write() // readTx.reset()
		})
		wg.Go(func() { // a range request
			readTxMu.RLock()
			readBuf.Read()
			readTxMu.RUnlock()
		})
		wg.Wait()
	}
}
