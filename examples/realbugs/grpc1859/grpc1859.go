// Package grpc1859 models transport send quota that is lost when a write
// fails half way, in grpc-go's HTTP/2 transport.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/1859
//	Kind:     deadlock (flow-control quota taken and never given back)
//
// Write first takes quota from the connection-wide send quota pool and then
// from the local send quota. The second step fails if the stream has been
// ended in the meantime, for example because the server reset it for
// sending a message over its size limit. On that error path Write returned
// without putting the connection-wide quota back. The peer never grants a
// window update for bytes that were not sent, so the quota was gone for
// good and later writes on other streams of the connection waited for it
// for ever. The fix adds the acquired quota back before returning the
// error.
package grpc1859

import "github.com/cB-Sigma/gotlaplus/tla"

// Model has two streams on one connection, each writing one frame. The
// server resets the first stream at some point.
func Model(fixed bool) func() {
	return func() {
		// Both pools hold enough for one frame. Taking the token is
		// acquiring the quota; sending it is adding the quota back.
		transportQuota := tla.NewChan[int]("t.sendQuotaPool", 1)
		localQuota := tla.NewChan[int]("t.localSendQuota", 1)
		transportQuota.Send(1)
		localQuota.Send(1)

		// write is http2Client.Write for one frame. It reports whether
		// the frame was sent.
		write := func(streamDone *tla.Chan[struct{}]) bool {
			ended := false
			tla.Select(
				transportQuota.OnRecv(func(int, bool) {}),
				streamDone.OnRecv(func(struct{}, bool) { ended = true }),
			)
			if ended {
				return false
			}
			tla.Select(
				localQuota.OnRecv(func(int, bool) {}),
				streamDone.OnRecv(func(struct{}, bool) { ended = true }),
			)
			if ended {
				if fixed {
					transportQuota.Send(1)
				}
				return false
			}
			tla.Yield("frame written")
			// The frame is flushed, which frees the local quota, and the
			// peer's window update refills the connection quota.
			localQuota.Send(1)
			transportQuota.Send(1)
			return true
		}

		firstDone := tla.NewChan[struct{}]("stream1.done", 0)
		secondDone := tla.NewChan[struct{}]("stream2.done", 0)

		tla.GoNamed("server", func() {
			// The message on stream 1 is over the server's limit.
			firstDone.Close()
		})
		tla.GoNamed("rpc1", func() {
			write(firstDone)
		})
		tla.GoNamed("rpc2", func() {
			write(secondDone)
		})
	}
}
