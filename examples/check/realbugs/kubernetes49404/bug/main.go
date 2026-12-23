// kubernetes49404 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/49404
//
// The proxy upgrade test recorded whether the backend websocket handler ran
// in a plain bool. The handler set it after writing its reply, on the
// server's goroutine, and the test read it as soon as it had the reply. The
// two accesses were not synchronised, and the read could also come first and
// see false.
//
// want: data race
package main

func main() {
	reply := make(chan string, 1)
	called := false

	// The backend handler runs on the server's goroutine.
	go func() {
		reply <- "hello"
		called = true
	}()

	<-reply
	if !called {
		panic("backend replied but the test saw called=false")
	}
}
