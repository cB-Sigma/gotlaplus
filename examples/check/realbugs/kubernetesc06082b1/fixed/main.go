// kubernetesc06082b1 reproduces a misuse of sync.WaitGroup that was fixed
// in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/06082b1bdf4c9ff93e5acf33da49f0b091a47d3e
//
// The goroutine map used by the volume controllers counted its running
// operations in a WaitGroup: Run called Add(1) and Wait called wg.Wait. An
// Add that takes the counter up from zero must happen before Wait, and
// nothing ordered a Run on an empty map against a concurrent Wait.
// The fix drops the WaitGroup: Wait takes the map's mutex and waits on a
// condition variable until the map is empty, and a finishing operation
// signals it.
//
// want: ok
package main

import "sync"

type goRoutineMap struct {
	lock       sync.Mutex
	cond       *sync.Cond
	operations map[string]bool
}

func (grm *goRoutineMap) Run(operationName string) {
	grm.lock.Lock()
	defer grm.lock.Unlock()
	if grm.operations[operationName] {
		return
	}
	grm.operations[operationName] = true
	go func() {
		defer grm.operationComplete(operationName)
	}()
}

func (grm *goRoutineMap) operationComplete(operationName string) {
	defer grm.cond.Signal()
	grm.lock.Lock()
	defer grm.lock.Unlock()
	delete(grm.operations, operationName)
}

func (grm *goRoutineMap) Wait() {
	grm.lock.Lock()
	defer grm.lock.Unlock()
	for len(grm.operations) > 0 {
		grm.cond.Wait()
	}
}

func main() {
	grm := &goRoutineMap{operations: map[string]bool{}}
	grm.cond = sync.NewCond(&grm.lock)
	go grm.Run("attach")
	grm.Wait()
}
