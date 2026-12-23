// cockroach10790 reproduces a goroutine leak that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/10790
//
// A command waits in the command queue for the commands it depends on. If
// its context is cancelled first, it leaves a goroutine behind that keeps
// waiting for those commands, because the queue needs the entry to stay
// until they finish. During shutdown the earlier commands may never finish,
// so that goroutine waited for ever.
// The fix makes it also watch the stopper and give up when the server is
// quiescing.
//
// want: ok
package main

import (
	"context"
	"math/rand"
)

func beginCmds(ctx context.Context, shouldQuiesce chan struct{}, chans []chan struct{}) {
	for i, ch := range chans {
		select {
		case <-ch:
		case <-ctx.Done():
			// The command is abandoned, but its queue entry must outlive
			// its prerequisites, so something has to wait for them.
			go func() {
				for _, ch := range chans[i:] {
					select {
					case <-ch:
					case <-shouldQuiesce:
						return
					}
				}
			}()
			return
		}
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	shouldQuiesce := make(chan struct{})
	chans := []chan struct{}{make(chan struct{}), make(chan struct{})}

	// The commands ahead of ours. Each one either completes, which closes
	// its channel, or is cut short by the shutdown.
	go func() {
		for _, ch := range chans {
			if rand.Intn(2) == 0 {
				return
			}
			close(ch)
		}
	}()

	go beginCmds(ctx, shouldQuiesce, chans)

	cancel()
	close(shouldQuiesce)
}
