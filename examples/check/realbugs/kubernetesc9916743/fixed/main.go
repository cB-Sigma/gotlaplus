// kubernetesc9916743 reproduces a goroutine leak that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/991674380b7773d73afaeafeac6242bf3b6e6001
//
// Every call to the Reflector's ListAndWatch started a goroutine that forces
// a resync of the store each time the resync timer fires. That goroutine only
// stopped when the reflector's stop channel was closed. ListAndWatch itself
// returns much more often, for example whenever the watch fails, and the
// reflector calls it again, so each return left one more goroutine behind.
// The fix adds a cancel channel that ListAndWatch closes when it returns and
// that the resync goroutine also selects on.
//
// want: ok
package main

import (
	"errors"
	"time"
)

type Reflector struct {
	resyncs int
}

func (r *Reflector) ListAndWatch(stopCh <-chan struct{}) error {
	resyncTimer := time.NewTimer(time.Second)
	cancelCh := make(chan struct{})
	defer close(cancelCh)
	go func() {
		for {
			select {
			case <-resyncTimer.C:
			case <-stopCh:
				return
			case <-cancelCh:
				return
			}
			// store.Resync
			r.resyncs++
		}
	}()

	// The watch fails.
	return errors.New("watch closed")
}

func main() {
	// Closed only when the whole reflector is stopped, which does not
	// happen here.
	stopCh := make(chan struct{})
	r := &Reflector{}
	r.ListAndWatch(stopCh)
}
