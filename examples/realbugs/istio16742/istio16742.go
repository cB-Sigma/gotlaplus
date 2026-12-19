// Package istio16742 models a data race fixed in Istio's Pilot.
//
//	Upstream: https://github.com/istio/istio/pull/16742
//	Kind:     data race
//
// When a workload's labels changed, WorkloadUpdate walked the table of
// connected proxies and set each matching proxy's WorkloadLabels to nil so
// that they would be looked up again. It held the read lock on the table,
// which protects the table and not the proxies in it, while the goroutine
// serving that proxy's stream read the labels to build routes. The fix
// leaves the field to the stream goroutine: WorkloadUpdate posts an event on
// a per-connection channel with a buffer of one, and the stream goroutine
// clears the labels itself when it receives it.
package istio16742

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is one proxy connection and one workload update. With fixed true
// the update goes through the connection's update channel.
func Model(fixed bool) func() {
	return func() {
		labels := race.New("modelNode.WorkloadLabels")
		clients := tla.NewRWMutex("adsClientsMutex")
		connected := tla.NewVar("adsClients has the connection", false)
		updateCh := tla.NewChan[struct{}]("updateChannel", 1)
		pushCh := tla.NewChan[struct{}]("pushChannel", 0)
		closed := tla.NewChan[struct{}]("stream closed", 0)

		pushRoutes := func() {
			// Building the routes matches virtual services against
			// the proxy's labels.
			labels.Read()
		}

		tla.GoNamed("stream", func() {
			// The first request registers the connection and gets a
			// push in reply.
			clients.Lock()
			connected.Store(true)
			clients.Unlock()
			pushRoutes()

			open := true
			for open {
				tla.Select(
					updateCh.OnRecv(func(struct{}, bool) { labels.Write() }),
					pushCh.OnRecv(func(struct{}, bool) { pushRoutes() }),
					closed.OnRecv(func(struct{}, bool) { open = false }),
				)
			}
		})

		tla.GoNamed("WorkloadUpdate", func() {
			defer closed.Close()

			clients.RLock()
			found := connected.Load()
			if found {
				if fixed {
					tla.Select(
						updateCh.OnSend(struct{}{}, func() {}),
						tla.Default(func() {}),
					)
				} else {
					labels.Write()
				}
			}
			clients.RUnlock()

			// The update is followed by a config push to the proxy.
			if found {
				pushCh.Send(struct{}{})
			}
		})
	}
}
