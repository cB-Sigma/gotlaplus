// Package etcdcb2a15ec models a deadlock in etcd's expect helper on macOS.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/b2a15ec327ead1caf6d6983092dae17e09c88dd1
//	Kind:     deadlock (a lock held across a read that only the lock's next owner can end)
//
// ExpectProcess reads a child's output from a pty in a background goroutine
// and guarded the pty file with a mutex, which the reader held for the whole
// of each blocking read. close waited for the child to exit and then took
// the same mutex to close the file. On macOS the read does not return when
// the child is killed, only when the file is closed, so the reader sat in
// the read with the mutex and close could never get it. The fix removes the
// mutex: closing the file is what makes the pending read return.
package etcdcb2a15ec

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is a process that prints nothing more, its reader goroutine and one
// call to close. The pty is a channel: a read blocks until the file is
// closed, which is the macOS behaviour described in the commit.
func Model(fixed bool) func() {
	return func() {
		ptyMu := tla.NewMutex("ptyMu")
		pty := tla.NewChan[string]("fpty", 0)
		var wg tla.WaitGroup

		wg.Add(1)
		tla.GoNamed("read", func() {
			defer wg.Done()
			for {
				if !fixed {
					ptyMu.Lock()
				}
				_, ok := pty.Recv() // ReadString
				if !fixed {
					ptyMu.Unlock()
				}
				if !ok {
					return
				}
			}
		})

		// close: the child has been killed and reaped; close the pty and
		// wait for the reader.
		if !fixed {
			ptyMu.Lock()
		}
		pty.Close()
		if !fixed {
			ptyMu.Unlock()
		}
		wg.Wait()
	}
}
