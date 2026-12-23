// kubernetes49404 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/49404
//
// The proxy upgrade test recorded whether the backend websocket handler ran
// in a plain bool. The handler set it after writing its reply, on the
// server's goroutine, and the test read it as soon as it had the reply. The
// two accesses were not synchronised, and the read could also come first and
// see false. The fix replaces the bool by an atomic counter that the handler
// increments before it does anything else.
//
// want: ok
package main

import "sync/atomic"

func main() {
	reply := make(chan string, 1)
	var timesCalled int32

	// The backend handler runs on the server's goroutine.
	go func() {
		atomic.AddInt32(&timesCalled, 1)
		reply <- "hello"
	}()

	<-reply
	if atomic.LoadInt32(&timesCalled) == 0 {
		panic("backend replied but the test saw called=false")
	}
}
