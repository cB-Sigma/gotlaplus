// Package etcdc7b7feb4 models a goroutine leak in etcd's lease HTTP client.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/7b7feb46fcf13da75f93797740ffc6034bb585ff
//	Kind:     goroutine leak (a send nobody will ever receive)
//
// TimeToLiveHTTP ran the HTTP request in a goroutine that reported its
// outcome on an unbuffered error channel, while the caller waited for either
// that report or the cancellation of its context. When the context was
// cancelled first the caller returned, and the request goroutine stayed
// blocked on its send for ever. The fix gives the channel a buffer, so the
// report can be left behind.
package etcdc7b7feb4

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one call to TimeToLiveHTTP. With fixed true the error channel is
// buffered, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		capacity := 0
		if fixed {
			capacity = 2
		}
		errc := tla.NewChan[string]("errc", capacity)
		ctxDone := tla.NewChan[struct{}]("ctx.Done", 0)

		tla.GoNamed("request", func() {
			if requestFailed := tla.Choose(false, true); requestFailed {
				errc.Send("request failed")
				return
			}
			if badBody := tla.Choose(false, true); badBody {
				errc.Send("cannot read response")
				return
			}
			errc.Send("")
		})

		// The caller's context can be cancelled at any moment.
		if cancelled := tla.Choose(false, true); cancelled {
			ctxDone.Close()
		}
		tla.Select(
			errc.OnRecv(func(string, bool) {}),
			ctxDone.OnRecv(func(struct{}, bool) {}),
		)
	}
}
