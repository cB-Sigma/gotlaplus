// Package syncthing5795 models a self-deadlock in Syncthing's protocol
// connection.
//
//	Upstream: https://github.com/syncthing/syncthing/pull/5795
//	Kind:     deadlock (a goroutine waiting for its own exit)
//
// Closing a connection closes the "closed" channel and then waits for the
// dispatcher loop to report that it has stopped. The dispatcher loop is also
// what calls the model's handlers, and a handler may decide to close the
// connection, for example on a bad ClusterConfig. In that case the dispatcher
// was waiting for itself. The fix has Close run the internal close in a new
// goroutine, so the handler returns and the loop can see the closed channel.
package syncthing5795

import "github.com/cB-Sigma/gotlaplus/tla"

// Model delivers one ClusterConfig whose handler closes the connection. With
// fixed true Close does not wait in the caller's goroutine.
func Model(fixed bool) func() {
	return func() {
		inbox := tla.NewChan[string]("inbox", 0)
		closed := tla.NewChan[struct{}]("closed", 0)
		dispatcherLoopStopped := tla.NewChan[struct{}]("dispatcherLoopStopped", 0)
		closeOnce := tla.NewOnce("closeOnce")

		internalClose := func() {
			closeOnce.Do(func() {
				closed.Close()
				dispatcherLoopStopped.Recv()
			})
		}

		closeConn := func() {
			if fixed {
				tla.GoNamed("internalClose", internalClose)
				return
			}
			internalClose()
		}

		// The receiving model rejects the config and closes the connection.
		handleClusterConfig := closeConn

		tla.GoNamed("dispatcherLoop", func() {
			defer dispatcherLoopStopped.Close()
			for {
				stop := false
				tla.Select(
					inbox.OnRecv(func(string, bool) {}),
					closed.OnRecv(func(struct{}, bool) { stop = true }),
				)
				if stop {
					return
				}
				handleClusterConfig()
			}
		})

		inbox.Send("ClusterConfig")
		dispatcherLoopStopped.Recv()
	}
}
