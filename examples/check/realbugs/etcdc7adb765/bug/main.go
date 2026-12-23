// etcdc7adb765 reproduces an order violation that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/7adb765660aa7548017583bcb338c5398c7c6fca
//
// A participating peer starts handler goroutines that post whatever arrives
// on its queue, and stop closes the queue and waits for them with a
// WaitGroup. Each handler added itself to the WaitGroup as its first
// statement, so a stop that came before a handler had been scheduled did not
// wait for it.
//
// want: panic: stop returned before every handler finished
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
		go p.handle()
	}
}

func (p *peer) handle() {
	p.wg.Add(1)
	for range p.queue {
	}
	atomic.AddInt32(&p.exited, 1)
	p.wg.Done()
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
