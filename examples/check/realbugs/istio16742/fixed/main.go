// istio16742 reproduces a data race that was fixed in Istio.
//
// Upstream: https://github.com/istio/istio/pull/16742
//
// When a workload's labels changed, Pilot's WorkloadUpdate walked the table
// of connected proxies and set the matching proxy's WorkloadLabels to nil so
// that they would be looked up again. It held the read lock on the table,
// which protects the table and not the proxies in it, while the goroutine
// serving that proxy's stream read the labels to build routes. The fix posts
// an event on a per-connection channel with a buffer of one, and the stream
// goroutine clears the labels itself when it receives it.
//
// want: ok
package main

import "sync"

type Proxy struct {
	WorkloadLabels []string
}

type XdsConnection struct {
	modelNode     *Proxy
	pushChannel   chan struct{}
	updateChannel chan struct{}
}

var (
	adsClients      = map[string]*XdsConnection{}
	adsClientsMutex sync.RWMutex
)

// pushRoutes matches virtual services against the proxy's labels.
func pushRoutes(con *XdsConnection) int {
	return len(con.modelNode.WorkloadLabels)
}

// StreamAggregatedResources serves one proxy's stream.
func StreamAggregatedResources(id string, closed <-chan struct{}) {
	con := &XdsConnection{
		modelNode:     &Proxy{WorkloadLabels: []string{"app=reviews"}},
		pushChannel:   make(chan struct{}),
		updateChannel: make(chan struct{}, 1),
	}
	// The first request registers the connection and gets a push in reply.
	adsClientsMutex.Lock()
	adsClients[id] = con
	adsClientsMutex.Unlock()
	pushRoutes(con)

	for {
		select {
		case <-con.updateChannel:
			con.modelNode.WorkloadLabels = nil
		case <-con.pushChannel:
			pushRoutes(con)
		case <-closed:
			return
		}
	}
}

// WorkloadUpdate is called when the labels of a workload change.
func WorkloadUpdate(id string) {
	adsClientsMutex.RLock()
	con, found := adsClients[id]
	if found {
		select {
		case con.updateChannel <- struct{}{}:
		default:
		}
	}
	adsClientsMutex.RUnlock()

	// The update is followed by a config push to the proxy.
	if found {
		con.pushChannel <- struct{}{}
	}
}

func main() {
	closed := make(chan struct{})
	go StreamAggregatedResources("sidecar~10.0.0.1", closed)
	WorkloadUpdate("sidecar~10.0.0.1")
	close(closed)
}
