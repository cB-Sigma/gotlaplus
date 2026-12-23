// moby7559 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/7559
//
// For every datagram the userland UDP proxy takes the connection tracking
// lock and, for a new client, dials the backend. When the dial failed the
// loop went on to the next datagram without unlocking, and locked the same
// mutex again at the top of the loop.
// The fix unlocks before the continue.
//
// want: ok
package main

import (
	"errors"
	"math/rand"
	"sync"
)

type UDPProxy struct {
	connTrackLock  sync.Mutex
	connTrackTable map[int]bool
}

// dial stands for net.DialUDP to the backend, which can fail.
func dial() error {
	if rand.Intn(2) == 0 {
		return errors.New("can't proxy a datagram to the backend")
	}
	return nil
}

func (proxy *UDPProxy) Run() {
	// Two datagrams arrive, each from a new client.
	for from := 0; from < 2; from++ {
		proxy.connTrackLock.Lock()
		if !proxy.connTrackTable[from] {
			if err := dial(); err != nil {
				proxy.connTrackLock.Unlock()
				continue
			}
			proxy.connTrackTable[from] = true
		}
		proxy.connTrackLock.Unlock()
		// Forward the datagram.
	}
}

func main() {
	proxy := &UDPProxy{connTrackTable: make(map[int]bool)}
	proxy.Run()
}
