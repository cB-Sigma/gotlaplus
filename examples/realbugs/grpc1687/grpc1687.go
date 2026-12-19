// Package grpc1687 models a send on a closed channel fixed in gRPC-Go.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/1687
//	Kind:     panic (send on a closed channel)
//
// The handler-based server transport queues every write as a function on its
// writes channel, and WriteStatus closes that channel once the status is
// queued. The transport's closed channel, which is what tells later writers
// to give up, was only closed afterwards by the HTTP handler. A Write that
// followed WriteStatus therefore still saw the transport as open and sent on
// the closed writes channel. The fix makes WriteStatus close the transport
// itself, before it closes writes, and serialises WriteStatus calls with a
// mutex.
package grpc1687

import "github.com/cB-Sigma/gotlaplus/tla"

// Model runs one stream whose handler writes the status and then tries to
// write a message. With fixed true WriteStatus closes the transport first.
func Model(fixed bool) func() {
	return func() {
		writes := tla.NewChan[string]("writes", 0)
		closedCh := tla.NewChan[struct{}]("closedCh", 0)
		closeOnce := tla.NewOnce("closeOnce")
		writeStatusMu := tla.NewMutex("writeStatusMu")

		closeTransport := func() {
			closeOnce.Do(closedCh.Close)
		}

		// do hands a write to the goroutine serving the HTTP request and
		// reports whether the transport was still open.
		do := func(what string) (queued bool) {
			closed := false
			tla.Select(
				closedCh.OnRecv(func(struct{}, bool) { closed = true }),
				tla.Default(func() {}),
			)
			if closed {
				return false
			}
			tla.Select(
				writes.OnSend(what, func() { queued = true }),
				closedCh.OnRecv(func(struct{}, bool) {}),
			)
			return queued
		}

		writeStatus := func() {
			if !fixed {
				do("status")
				writes.Close()
				return
			}
			writeStatusMu.Lock()
			defer writeStatusMu.Unlock()
			if do("status") {
				closeTransport()
				writes.Close()
			}
		}

		tla.GoNamed("handler", func() {
			writeStatus()
			do("message") // Write after WriteStatus
		})

		// HandleStreams: run queued writes until the stream is finished.
		for running := true; running; {
			tla.Select(
				writes.OnRecv(func(_ string, ok bool) { running = ok }),
				closedCh.OnRecv(func(struct{}, bool) { running = false }),
			)
		}
	}
}
