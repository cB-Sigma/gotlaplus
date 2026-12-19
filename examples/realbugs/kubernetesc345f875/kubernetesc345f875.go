// Package kubernetesc345f875 models a race in the kube-aggregator proxy
// upgrade test.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/345f875c51c0acd909f206b855d158b8e3adbbb3
//	Kind:     order violation (a flag read before the other goroutine sets it)
//
// The test's backend websocket handler set a plain "called" flag as its last
// statement, after it had written the reply. The test goroutine checked the
// flag as soon as it had read that reply. Nothing ordered the handler's
// write before the test's read, so the race detector complained and the
// check could see false for a backend that had in fact been called. The fix
// counts the call with an atomic at the top of the handler, before anything
// is sent back.
package kubernetesc345f875

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one proxied websocket exchange followed by the test's check. With
// fixed true the handler records the call before it replies.
func Model(fixed bool) func() {
	return func() {
		called := tla.NewVar("called", false)
		request := tla.NewChan[string]("to backend", 1)
		reply := tla.NewChan[string]("from backend", 1)

		tla.GoNamed("backend handler", func() {
			if fixed {
				called.Store(true)
			}
			body, _ := request.Recv()
			reply.Send("hello " + body)
			if !fixed {
				called.Store(true)
			}
		})

		// The test sends through the proxy and reads the answer.
		request.Send("world")
		reply.Recv()
		tla.Assert(called.Load(), "expected called=true, got false")
	}
}
