// Package mobyc52c0f36 models a send on a closed channel in Docker's journald
// log reader.
//
//	Upstream: https://github.com/moby/moby/commit/52c0f36f7b7aa794932fa41dfe50dc85f78e6146
//	Kind:     send on closed channel (the starter closes a channel its worker still uses)
//
// When following a log, readLogs started a worker goroutine that keeps
// sending journal entries on the watcher's message channel. readLogs itself
// closed that channel, and the journal handle, when it returned. Once the
// client stopped following, readLogs returned while the worker could still be
// in the middle of an entry, and the worker's next send hit a closed channel.
// The fix leaves the cleanup to the worker when a follower was started.
package mobyc52c0f36

import "github.com/cB-Sigma/gotlaplus/tla"

// Model follows a journal that has one more entry to deliver.
func Model(fixed bool) func() {
	return func() {
		msg := tla.NewChan[string]("logWatcher.Msg", 0)
		pipeClosed := tla.NewChan[struct{}]("close notification pipe", 0)

		tla.GoNamed("client", func() {
			for range msg.All() {
			}
		})

		tla.GoNamed("follower", func() {
			// wait_for_data_or_close: is there data, or were we told to stop?
			stop := false
			tla.Select(
				pipeClosed.OnRecv(func(struct{}, bool) { stop = true }),
				tla.Default(func() {}),
			)
			if !stop {
				msg.Send("journal entry")
			}
			if fixed {
				msg.Close()
			}
		})

		// readLogs: the client has closed the watcher. Tell the follower
		// and return.
		pipeClosed.Close()
		if !fixed {
			msg.Close()
		}
	}
}
