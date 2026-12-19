// Package etcd8194 models a data race between two tests fixed in etcd.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/8194
//	Kind:     data race (background loop left running reads a global a later test writes)
//
// Every lessor starts a loop that looks at the package variable
// leaseRevokeRate on each pass. The lessor tests created lessors and never
// stopped them, so those loops were still running when a later test changed
// leaseRevokeRate for its own purposes. The fix adds "defer le.Stop()" to the
// tests; Stop closes the lessor's stop channel and waits for the loop to exit.
package etcd8194

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model runs two tests one after the other, as "go test" does. With fixed
// true the first test stops its lessor before it returns.
func Model(fixed bool) func() {
	return func() {
		revokeRate := race.New("leaseRevokeRate")

		// TestLessorGrant: create a lessor, use it, return.
		stopC := tla.NewChan[struct{}]("lessor.stopC", 0)
		doneC := tla.NewChan[struct{}]("lessor.doneC", 0)
		tla.GoNamed("lessor loop", func() {
			defer doneC.Close()
			// The real loop runs until stopped; two passes are enough here.
			for pass := 0; pass < 2; pass++ {
				revokeRate.Read() // rate limit on how many leases to revoke
				stopped := false
				tla.Select(
					stopC.OnRecv(func(struct{}, bool) { stopped = true }),
					tla.Default(func() {}), // the 500ms timer fired first
				)
				if stopped {
					return
				}
			}
		})
		if fixed {
			// le.Stop()
			stopC.Close()
			doneC.Recv()
		}

		// TestLessorRenewExtendPileup: lower the rate, restore it at the end.
		revokeRate.Read()
		revokeRate.Write()
		revokeRate.Write()
	}
}
