// etcd7443 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/7443
//
// The client balancer told gRPC which addresses to keep by sending on its
// notify channel, which has room for one message, from inside Up and the
// down callback while holding the balancer mutex. gRPC calls both with the
// connection's own mutex held, and the goroutine that reads the notify
// channel also takes connection mutexes to tear connections down. When a
// second notification arrived before the first was read, the sender blocked
// holding both mutexes and the reader blocked on the connection mutex.
//
// want: deadlock
package main

import (
	"errors"
	"math/rand"
	"sync"
)

var errClosing = errors.New("grpc: the connection is closing")

type simpleBalancer struct {
	addrs    []string
	notifyCh chan []string

	mu sync.RWMutex
	// upc closes when an address is pinned.
	upc chan struct{}
	// pinAddr is the address the client sends its requests to.
	pinAddr string
	closed  bool
}

func newSimpleBalancer(eps []string) *simpleBalancer {
	sb := &simpleBalancer{
		addrs:    eps,
		notifyCh: make(chan []string, 1),
		upc:      make(chan struct{}),
	}
	return sb
}

func (b *simpleBalancer) Notify() <-chan []string { return b.notifyCh }

// Up is called by gRPC when a connection to addr is ready. It returns the
// function gRPC calls when that connection goes down.
func (b *simpleBalancer) Up(addr string) func(error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return func(err error) {}
	}
	if b.pinAddr == "" {
		// Pin the first address that connects.
		close(b.upc)
		b.pinAddr = addr
		// Close the connections that are not pinAddr.
		b.notifyCh <- []string{addr}
	}

	return func(err error) {
		b.mu.Lock()
		if b.pinAddr == addr {
			b.upc = make(chan struct{})
			b.pinAddr = ""
			// Reconnect to all endpoints.
			b.notifyCh <- b.addrs
		}
		b.mu.Unlock()
	}
}

func (b *simpleBalancer) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	close(b.notifyCh)
	b.pinAddr = ""
}

// addrConn is gRPC's connection to one address.
type addrConn struct {
	mu       sync.Mutex
	addr     string
	down     func(error)
	tornDown bool
}

// transportReady runs when the connection's transport has been set up.
func (ac *addrConn) transportReady(b *simpleBalancer) {
	ac.mu.Lock()
	if !ac.tornDown {
		ac.down = b.Up(ac.addr)
	}
	ac.mu.Unlock()
}

// transportLost runs when the connection's transport breaks.
func (ac *addrConn) transportLost(err error) {
	ac.mu.Lock()
	if ac.down != nil {
		ac.down(err)
		ac.down = nil
	}
	ac.mu.Unlock()
}

func (ac *addrConn) tearDown(err error) {
	ac.mu.Lock()
	if ac.down != nil {
		ac.down(err)
		ac.down = nil
	}
	ac.tornDown = true
	ac.mu.Unlock()
}

type ClientConn struct {
	balancer *simpleBalancer
	conns    []*addrConn
}

// lbWatcher tears down the connections the balancer no longer lists.
func (cc *ClientConn) lbWatcher() {
	for addrs := range cc.balancer.Notify() {
		for _, ac := range cc.conns {
			keep := false
			for _, a := range addrs {
				if a == ac.addr {
					keep = true
					break
				}
			}
			if !keep {
				ac.tearDown(errClosing)
			}
		}
	}
}

func main() {
	eps := []string{"a:2379", "b:2379"}
	cc := &ClientConn{balancer: newSimpleBalancer(eps)}
	for _, ep := range eps {
		cc.conns = append(cc.conns, &addrConn{addr: ep})
	}
	go cc.lbWatcher()

	// The first endpoint comes up and may break again; the second is
	// slower and becomes ready after that.
	cc.conns[0].transportReady(cc.balancer)
	if rand.Intn(2) == 0 {
		cc.conns[0].transportLost(errors.New("connection reset"))
	}
	cc.conns[1].transportReady(cc.balancer)

	// The application closes the client once both connections have settled.
	cc.balancer.Close()
}
