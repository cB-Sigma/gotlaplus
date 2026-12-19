// Package etcdccb9a3e0 models a goroutine leak in the etcd v2 HTTP client.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/cb9a3e04b141d150a370f1e6329428b621742041
//	Kind:     goroutine leak (a derived context that is never cancelled)
//
// simpleHTTPClient.Do derived a cancellable context from the caller's and,
// when a header timeout was configured, derived a second one with a timeout
// and stored it in the same variables. Only the second cancel function was
// ever called. The first context kept its goroutine, which waits for the
// parent or the child to be done, for as long as the caller's context
// lived. The fix creates exactly one derived context.
package etcdccb9a3e0

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is one call to Do with a header timeout set, under a caller's
// context that is never cancelled.
func Model(fixed bool) func() {
	return func() {
		parentDone := tla.NewChan[struct{}]("ctx.Done", 0)

		// derive is context.WithCancel or WithTimeout as the commit
		// describes it: a goroutine that lives until the parent or the
		// child is done. It returns the child's cancel function.
		derive := func(name string) (cancel func()) {
			done := tla.NewChan[struct{}](name+".Done", 0)
			tla.GoNamed(name, func() {
				tla.Select(
					parentDone.OnRecv(func(struct{}, bool) {}),
					done.OnRecv(func(struct{}, bool) {}),
				)
			})
			return done.Close
		}

		var hcancel func()
		if !fixed {
			hcancel = derive("WithCancel")
		}
		// headerTimeout > 0
		hcancel = derive("WithTimeout")

		// ... the request runs ...
		hcancel() // deferred
	}
}
