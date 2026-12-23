// etcdcb2a15ec reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/b2a15ec327ead1caf6d6983092dae17e09c88dd1
//
// ExpectProcess reads a child's output from a pty in a background goroutine
// and guarded the pty file with a mutex, which the reader held for the whole
// of each blocking read. close took the same mutex to close the file. On
// macOS the read only returns when the file is closed, so the reader sat in
// the read with the mutex and close could never get it. The fix removes the
// mutex: closing the file is what makes the pending read return.
//
// want: ok
package main

import "sync"

type ExpectProcess struct {
	// fpty stands for the pty file: a read blocks until there is output or
	// the file is closed.
	fpty chan string
	wg   sync.WaitGroup
}

func (ep *ExpectProcess) read() {
	defer ep.wg.Done()
	for {
		_, ok := <-ep.fpty // ReadString
		if !ok {
			return
		}
	}
}

// close runs after the child has been killed and reaped.
func (ep *ExpectProcess) close() {
	close(ep.fpty)
	ep.wg.Wait()
}

func main() {
	ep := &ExpectProcess{fpty: make(chan string)}
	ep.wg.Add(1)
	go ep.read()
	ep.close()
}
