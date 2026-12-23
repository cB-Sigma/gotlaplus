// kubernetesc842f15c reproduces an order violation that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/842f15c3c62a510f3b1718bf1f086b8951533999
//
// wait.JitterUntil calls a function periodically until a stop channel is
// closed. It checked the stop channel once before the loop and after that
// only in the select that also waits for the timer. When both the timer and
// the stop channel are ready, select picks either one, so with a short period
// the function could run again after stop had been closed. The fix checks the
// stop channel at the top of every iteration.
//
// want: ok
package main

import "time"

func JitterUntil(f func(), period time.Duration, stopCh <-chan struct{}) {
	for {
		select {
		case <-stopCh:
			return
		default:
		}

		f()

		t := time.NewTimer(period)
		select {
		case <-stopCh:
			return
		case <-t.C:
		}
	}
}

func main() {
	stopCh := make(chan struct{})
	calls := 0
	JitterUntil(func() {
		calls++
		if calls > 1 {
			panic("f ran again after the stop channel was closed")
		}
		close(stopCh)
	}, 0, stopCh)
}
