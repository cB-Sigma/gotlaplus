// Package etcd7443 models a deadlock between etcd's client balancer and
// gRPC's address watcher.
//
//	Upstream: https://github.com/etcd-io/etcd/pull/7443
//	Kind:     deadlock (a channel send under a mutex, with the only reader stuck)
//
// The balancer told gRPC which addresses to keep by sending on its notify
// channel, which has room for one message, from inside Up and the down
// callback while holding the balancer mutex. gRPC calls both with the
// connection's own mutex held, and the goroutine that reads the notify
// channel also takes connection mutexes to tear connections down. When a
// second notification arrived before the first was read, the sender blocked
// holding both mutexes, the reader blocked on the connection mutex, and a
// later Close hung on the balancer mutex. The fix moves the sends to a
// dedicated goroutine that is woken through channels closed under the lock
// and that gives up when the balancer is closed.
package etcd7443

import "github.com/cB-Sigma/gotlaplus/tla"

const (
	addrA = 1 << iota
	addrB
	allAddrs = addrA | addrB
)

// balancerState is everything the balancer mutex protects.
type balancerState struct {
	PinAddr int // 0 when nothing is pinned
	Closed  bool
	// Only the fix uses the two below. Upstream replaces upc and downc
	// with fresh channels; here each replacement is the next element of
	// a slice and these are the current indexes. DownGen is -1 while
	// downc is nil.
	UpGen, DownGen int
}

type balancer struct {
	fixed    bool
	mu       *tla.Mutex
	state    *tla.Var[balancerState]
	notifyCh *tla.Chan[int] // a set of addresses, as a bit mask

	// Only the fix uses what follows.
	upc, downc   []*tla.Chan[struct{}]
	stopc, donec *tla.Chan[struct{}]
}

func newBalancer(fixed bool) *balancer {
	b := &balancer{
		fixed:    fixed,
		mu:       tla.NewMutex("balancer.mu"),
		state:    tla.NewVar("balancer", balancerState{DownGen: -1}),
		notifyCh: tla.NewChan[int]("notifyCh", 1),
		stopc:    tla.NewChan[struct{}]("stopc", 0),
		donec:    tla.NewChan[struct{}]("donec", 0),
	}
	// Two connections can pin at most twice and unpin at most twice.
	// (A torn-down connection is not dialled again in this model.)
	for range 3 {
		b.upc = append(b.upc, tla.NewChan[struct{}]("upc", 0))
		b.downc = append(b.downc, tla.NewChan[struct{}]("downc", 0))
	}
	return b
}

// up is Balancer.Up.
func (b *balancer) up(addr int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.state.Load()
	if st.Closed || st.PinAddr != 0 {
		return // closed, or another address is pinned already
	}
	st.PinAddr = addr
	st.DownGen++
	b.state.Store(st)
	if b.fixed {
		b.upc[st.UpGen].Close()
	} else {
		// Ask gRPC to close every connection but this one.
		b.notifyCh.Send(addr)
	}
}

// down is the callback Up returns for addr.
func (b *balancer) down(addr int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.state.Load()
	if st.PinAddr != addr {
		return
	}
	st.PinAddr = 0
	st.UpGen++
	b.state.Store(st)
	if b.fixed {
		b.downc[st.DownGen].Close()
	} else {
		// Ask gRPC to reconnect to all endpoints.
		b.notifyCh.Send(allAddrs)
	}
}

// updateNotifyLoop is the goroutine the fix adds. It is the only sender on
// notifyCh and never holds the mutex while sending.
func (b *balancer) updateNotifyLoop() {
	defer b.donec.Close()
	stopped := false
	onStop := b.stopc.OnRecv(func(struct{}, bool) { stopped = true })
	// Upstream loops for ever. The model runs one round, which announces
	// one pin and one unpin, and then only waits to be stopped.
	for range 1 {
		// Upstream takes the read lock around each of these two
		// reads. Writers change the state in a single Store, so a
		// bare Load sees the same values and saves steps.
		upc := b.upc[b.state.Load().UpGen]
		upc.Recv()
		st := b.state.Load()
		if st.PinAddr != 0 {
			tla.Select(b.notifyCh.OnSend(st.PinAddr, func() {}), onStop)
			if stopped {
				return
			}
		}

		cases := []tla.Case{onStop}
		if st.DownGen >= 0 {
			cases = append(cases, b.downc[st.DownGen].OnRecv(func(struct{}, bool) {
				tla.Select(b.notifyCh.OnSend(allAddrs, func() {}), onStop)
			}))
		}
		tla.Select(cases...)
		if stopped {
			return
		}
	}
	b.stopc.Recv()
}

func (b *balancer) close() {
	b.mu.Lock()
	st := b.state.Update(func(st balancerState) balancerState {
		st.Closed = true
		st.PinAddr = 0
		return st
	})
	if !b.fixed {
		b.notifyCh.Close()
		b.mu.Unlock()
		return
	}
	b.stopc.Close()
	// Release anything waiting on upc, unless it is closed already.
	upc := b.upc[st.UpGen]
	tla.Select(
		upc.OnRecv(func(struct{}, bool) {}),
		tla.Default(func() { upc.Close() }),
	)
	b.mu.Unlock()
	b.donec.Recv()
	b.notifyCh.Close()
}

// Model starts where gRPC has connections to two endpoints in progress. The
// first one comes up and may break again, the second comes up, and then the
// balancer is closed.
func Model(fixed bool) func() {
	return func() {
		b := newBalancer(fixed)
		if fixed {
			tla.GoNamed("updateNotifyLoop", b.updateNotifyLoop)
		}

		// gRPC calls Up and the down callback with the connection's
		// own mutex held.
		acA := tla.NewMutex("acA.mu")
		acB := tla.NewMutex("acB.mu")

		// connect is what a connection's goroutine does once its
		// transport is ready: report the address as up.
		connect := func(addr int, ac *tla.Mutex) {
			ac.Lock()
			b.up(addr)
			ac.Unlock()
		}
		// drop is what happens when a transport breaks or when
		// lbWatcher tears the connection down: the down callback runs.
		// Calling it for an address that never came up is harmless, so
		// the model does not track whether Up has happened.
		drop := func(addr int, ac *tla.Mutex) {
			ac.Lock()
			b.down(addr)
			ac.Unlock()
		}

		// The two connection goroutines are folded into one: endpoint
		// B is slower and becomes ready only after A has come up and
		// possibly broken again. That order is the one the bug needs,
		// and it keeps the state space small.
		transports := tla.NewWaitGroup("transports")
		transports.Add(1)
		tla.GoNamed("transports", func() {
			defer transports.Done()
			connect(addrA, acA)
			if connectionLost := tla.Choose(false, true); connectionLost {
				drop(addrA, acA)
			}
			connect(addrB, acB)
		})

		tla.GoNamed("lbWatcher", func() {
			// Tear down the connections the balancer no longer
			// lists. Both addresses are being dialled already, so
			// there is never anything to add.
			open := allAddrs
			for addrs := range b.notifyCh.All() {
				if addrs&addrA == 0 && open&addrA != 0 {
					open &^= addrA
					drop(addrA, acA)
				}
				if addrs&addrB == 0 && open&addrB != 0 {
					open &^= addrB
					drop(addrB, acB)
				}
			}
		})

		// The application closes the client once both connections
		// have settled.
		transports.Wait()
		b.close()
	}
}
