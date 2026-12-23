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
// The fix moves the sends to a dedicated goroutine that is woken through
// channels closed under the lock and that gives up when the balancer is
// closed.
//
// want: ok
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
	// downc closes when the pinned address goes down.
	downc chan struct{}
	// stopc stops updateNotifyLoop, and donec closes when it has returned.
	stopc chan struct{}
	donec chan struct{}
	// pinAddr is the address the client sends its requests to.
	pinAddr string
	closed  bool
}

func newSimpleBalancer(eps []string) *simpleBalancer {
	sb := &simpleBalancer{
		addrs:    eps,
		notifyCh: make(chan []string, 1),
		upc:      make(chan struct{}),
		stopc:    make(chan struct{}),
		donec:    make(chan struct{}),
	}
	go sb.updateNotifyLoop()
	return sb
}

func (b *simpleBalancer) Notify() <-chan []string { return b.notifyCh }

func (b *simpleBalancer) updateNotifyLoop() {
	defer close(b.donec)

	for {
		b.mu.RLock()
		upc := b.upc
		b.mu.RUnlock()
		var downc chan struct{}
		select {
		case <-upc:
			// Up sets pinAddr and downc as a pair under b.mu.
			b.mu.RLock()
			addr := b.pinAddr
			downc = b.downc
			b.mu.RUnlock()
			if addr == "" {
				break
			}
			// Close the connections that are not pinAddr.
			select {
			case b.notifyCh <- []string{addr}:
			case <-b.stopc:
				return
			}
		case <-b.stopc:
			return
		}
		if downc == nil {
			continue
		}
		select {
		case <-downc:
			// Reconnect to all endpoints.
			select {
			case b.notifyCh <- b.addrs:
			case <-b.stopc:
				return
			}
		case <-b.stopc:
			return
		}
	}
}

// Up is called by gRPC when a connection to addr is ready. It returns the
// function gRPC calls when that connection goes down.
func (b *simpleBalancer) Up(addr string) func(error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return func(err error) {}
	}
	if b.pinAddr != "" {
		return func(err error) {}
	}
	// Pin the first address that connects.
	close(b.upc)
	b.downc = make(chan struct{})
	b.pinAddr = addr

	return func(err error) {
		b.mu.Lock()
		b.upc = make(chan struct{})
		close(b.downc)
		b.pinAddr = ""
		b.mu.Unlock()
	}
}

func (b *simpleBalancer) Close() {
	b.mu.Lock()
	b.closed = true
	close(b.stopc)
	b.pinAddr = ""
	// Close may be called before Up: release anything waiting on upc.
	select {
	case <-b.upc:
	default:
		close(b.upc)
	}
	b.mu.Unlock()

	// Wait for updateNotifyLoop to finish.
	<-b.donec
	close(b.notifyCh)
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
