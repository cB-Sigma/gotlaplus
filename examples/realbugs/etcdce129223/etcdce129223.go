// Package etcdce129223 models a panic when etcd's v3 client resumes a watch
// after reconnecting.
//
//	Upstream: https://github.com/etcd-io/etcd/commit/e129223dbebaa5a13b9564dea27fdcd5bbebb317
//	Kind:     atomicity violation (a revision read, then used after it moved on)
//
// Every watch has a serveStream goroutine that hands buffered responses to
// the subscriber and records the revision of the last one delivered. After
// a reconnect, resumeWatchers read that revision, re-created the watch on
// the server from it and then told serveStream the revision it had resumed
// from. serveStream kept delivering in the meantime, so the revision it was
// told could be behind its own, and it panicked with "unexpected resume
// revision". The fix first sends a pause message that makes serveStream
// drop its buffer and stop delivering until the resume is complete.
package etcdce129223

import "github.com/cB-Sigma/gotlaplus/tla"

const pause = -1

// Model is one watch with a single buffered response at revision 2, a
// subscriber, and one resume.
func Model(fixed bool) func() {
	return func() {
		lastRev := tla.NewVar("ws.lastRev", 1)
		outc := tla.NewChan[int]("ws.outc", 0)
		resumec := tla.NewChan[int]("ws.resumec", 0)
		donec := tla.NewChan[struct{}]("watcher.donec", 0)

		tla.GoNamed("subscriber", func() {
			tla.Select(
				outc.OnRecv(func(int, bool) {}),
				donec.OnRecv(func(struct{}, bool) {}),
			)
		})

		tla.GoNamed("serveStream", func() {
			buffered := []int{2}
			for resumed := false; !resumed; {
				onResume := resumec.OnRecv(func(rev int, _ bool) {
					buffered = nil
					if rev == pause {
						return
					}
					if rev != lastRev.Load() {
						panic("unexpected resume revision")
					}
					resumed = true
				})
				if len(buffered) == 0 {
					tla.Select(onResume)
					continue
				}
				tla.Select(
					outc.OnSend(buffered[0], func() {
						lastRev.Store(buffered[0])
						buffered = buffered[1:]
					}),
					onResume,
				)
			}
		})

		// resumeWatchers, for this one stream.
		if fixed {
			resumec.Send(pause)
		}
		rev := lastRev.Load()
		tla.Yield("watch re-created on the server from the revision read")
		resumec.Send(rev)
		donec.Close()
	}
}
