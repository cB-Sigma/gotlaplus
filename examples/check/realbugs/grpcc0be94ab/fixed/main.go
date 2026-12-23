// grpcc0be94ab reproduces a data race that was fixed in grpc-go.
//
// Upstream: https://github.com/grpc/grpc-go/commit/0be94ab3f591b9b6ba5b3c5702c0701e92b4bc28
//
// Conn.Wait checks under the connection mutex whether the connection is
// ready and, if so, returns its transport. It unlocked the mutex first and
// read the transport field afterwards. The goroutine that reconnects
// replaces that field while holding the mutex, so the read could overlap
// the write. The fix copies the field into a local variable before
// unlocking.
//
// want: ok
package main

import "sync"

type ClientTransport struct {
	id int
}

type Conn struct {
	mu        sync.Mutex
	ready     bool
	transport *ClientTransport
}

// resetTransport installs a freshly created transport.
func (cc *Conn) resetTransport(id int) {
	t := &ClientTransport{id: id}
	cc.mu.Lock()
	cc.ready = true
	cc.transport = t
	cc.mu.Unlock()
}

// Wait returns the transport of a ready connection.
func (cc *Conn) Wait() *ClientTransport {
	cc.mu.Lock()
	if !cc.ready {
		cc.mu.Unlock()
		return nil
	}
	t := cc.transport
	cc.mu.Unlock()
	return t
}

func main() {
	cc := &Conn{}
	cc.resetTransport(1)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		// The old transport failed; a new one replaces it.
		cc.resetTransport(2)
	}()

	// An RPC asks for the transport meanwhile.
	cc.Wait()
	wg.Wait()
}
