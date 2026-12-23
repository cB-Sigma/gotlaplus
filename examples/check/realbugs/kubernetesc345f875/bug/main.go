// kubernetesc345f875 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/345f875c51c0acd909f206b855d158b8e3adbbb3
//
// In the kube-aggregator proxy upgrade test the backend websocket handler set
// a plain "called" flag as its last statement, after it had written the
// reply. The test goroutine checked the flag as soon as it had read that
// reply. Nothing ordered the write before the read, so the check could see
// false for a backend that had in fact been called.
//
// want: data race
package main

func main() {
	called := false
	request := make(chan string, 1)
	reply := make(chan string, 1)

	// The backend handler.
	go func() {
		body := <-request
		reply <- "hello " + body
		called = true
	}()

	// The test sends through the proxy and reads the answer.
	request <- "world"
	<-reply
	if !called {
		panic("expected called=true, got false")
	}
}
