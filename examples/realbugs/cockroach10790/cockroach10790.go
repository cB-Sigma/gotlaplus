// Package cockroach10790 models a goroutine leak fixed in CockroachDB.
//
//	Upstream: https://github.com/cockroachdb/cockroach/pull/10790
//	Kind:     goroutine leak (a receive nobody will ever satisfy)
//
// A command waits in the command queue for the commands it depends on. If
// its context is cancelled first, it leaves a goroutine behind that keeps
// waiting for those commands, because the queue needs the entry to stay
// until they finish. During shutdown the earlier commands may never finish,
// so that goroutine waited for ever. The fix makes it also watch the
// stopper and give up when the server is quiescing.
package cockroach10790

import "github.com/cB-Sigma/gotlaplus/tla"

const prerequisites = 2

// Model is one call to beginCmds with two prerequisite commands, a context
// that gets cancelled and a server that then shuts down. With fixed true the
// goroutine left behind also listens for the stopper.
func Model(fixed bool) func() {
	return func() {
		ctxDone := tla.NewChan[struct{}]("ctx.Done", 0)
		quiesce := tla.NewChan[struct{}]("stopper.shouldQuiesce", 0)
		var pending [prerequisites]*tla.Chan[struct{}]
		for i := range pending {
			pending[i] = tla.NewChan[struct{}]("prerequisite", 0)
		}

		// The commands ahead of ours. Each one either completes, which
		// closes its channel, or is cut short by the shutdown.
		tla.GoNamed("earlierCommands", func() {
			for _, ch := range pending {
				if completes := tla.Choose(true, false); !completes {
					return
				}
				ch.Close()
			}
		})

		tla.GoNamed("beginCmds", func() {
			for _, ch := range pending {
				cancelled := false
				tla.Select(
					ch.OnRecv(func(struct{}, bool) {}),
					ctxDone.OnRecv(func(struct{}, bool) { cancelled = true }),
				)
				if !cancelled {
					continue
				}
				// The command is abandoned, but its queue entry must
				// outlive its prerequisites, so something has to wait.
				tla.GoNamed("waitOut", func() {
					for _, ch := range pending {
						if !fixed {
							ch.Recv()
							continue
						}
						quiescing := false
						tla.Select(
							ch.OnRecv(func(struct{}, bool) {}),
							quiesce.OnRecv(func(struct{}, bool) { quiescing = true }),
						)
						if quiescing {
							return
						}
					}
				})
				return
			}
		})

		ctxDone.Close()
		quiesce.Close()
	}
}
