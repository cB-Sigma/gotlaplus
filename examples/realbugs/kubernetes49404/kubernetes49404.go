// Package kubernetes49404 models a data race fixed in a Kubernetes test.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/49404
//	Kind:     data race (flag written by a handler goroutine, read by the test)
//
// The proxy upgrade test recorded whether the backend websocket handler ran
// in a plain bool. The handler set it after writing its reply, on the
// server's goroutine, and the test read it as soon as it had the reply. The
// two accesses were not synchronised, and the read could also come first and
// see false. The fix replaces the bool by an atomic counter that the handler
// increments before it does anything else.
package kubernetes49404

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is one test case that expects the backend to be called. With fixed
// true the flag is an atomic counter bumped at the start of the handler.
func Model(fixed bool) func() {
	return func() {
		reply := tla.NewChan[string]("reply", 1)

		if fixed {
			timesCalled := tla.NewVar("timesCalled", 0)

			tla.GoNamed("backend handler", func() {
				timesCalled.Update(func(n int) int { return n + 1 })
				reply.Send("hello")
			})

			reply.Recv()
			called := timesCalled.Load() > 0
			tla.Assert(called, "backend replied but the test saw called=false")
			return
		}

		called := race.New("called")

		tla.GoNamed("backend handler", func() {
			reply.Send("hello")
			called.Write() // called = true
		})

		reply.Recv()
		called.Read() // if called != tc.ExpectCalled
	}
}
