// etcdc7adb765 reproduces an order violation that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/7adb765660aa7548017583bcb338c5398c7c6fca
//
// A participating peer starts handler goroutines that post whatever arrives
// on its queue, and stop closes the queue and waits for them with a
// WaitGroup. Each handler added itself to the WaitGroup as its first
// statement, so a stop that came before a handler had been scheduled did not
// wait for it. The fix calls Add in participate, before each go statement,
// and defers Done in the handler.
//
// want: ok
package main

import (
	"sync"
	"sync/atomic"
)

const handlers = 2

type peer struct {
	queue  chan string
	wg     sync.WaitGroup
	exited int32
}

func (p *peer) participate() {
	for i := 0; i < handlers; i++ {
		p.wg.Add(1)
		go p.handle()
	}
}

func (p *peer) handle() {
	defer p.wg.Done()
	for range p.queue {
	}
	atomic.AddInt32(&p.exited, 1)
}

func (p *peer) stop() {
	close(p.queue)
	p.wg.Wait()
}

func main() {
	p := &peer{queue: make(chan string)}
	p.participate()
	p.stop()
	if atomic.LoadInt32(&p.exited) != handlers {
		panic("stop returned before every handler finished")
	}
}
