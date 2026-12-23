// kubernetes6632 reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/6632
//
// In the vendored SPDY idle-timeout framer every WriteFrame took the write
// lock and sent on resetChan to push back the idle timer. The monitor
// goroutine was the only receiver. When the connection closed, the monitor
// stopped receiving and took the write lock to close resetChan, but a writer
// already inside WriteFrame held that lock and was waiting for the monitor. The
// fix starts a goroutine that drains resetChan before the monitor asks for
// the lock.
//
// want: ok
package main

import "sync"

type idleAwareFramer struct {
	writeLock sync.Mutex
	resetChan chan struct{}
	closeChan chan struct{} // the connection's closeChan
}

func (i *idleAwareFramer) monitor() {
	resetChan := i.resetChan
Loop:
	for {
		select {
		case <-resetChan:
			// restart the idle timer
		case <-i.closeChan:
			break Loop
		}
	}

	// Drain resetChan so that a writer already inside WriteFrame can finish.
	go func() {
		for range resetChan {
		}
	}()

	i.writeLock.Lock()
	close(resetChan)
	i.resetChan = nil
	i.writeLock.Unlock()
}

func (i *idleAwareFramer) WriteFrame() {
	i.writeLock.Lock()
	defer i.writeLock.Unlock()
	if i.resetChan == nil {
		return
	}
	i.resetChan <- struct{}{}
}

func main() {
	i := &idleAwareFramer{
		resetChan: make(chan struct{}),
		closeChan: make(chan struct{}),
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		i.monitor()
	}()
	go func() {
		defer wg.Done()
		i.WriteFrame()
	}()

	close(i.closeChan) // the connection goes away
	wg.Wait()
}
