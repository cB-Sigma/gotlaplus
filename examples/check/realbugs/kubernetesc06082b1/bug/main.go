// kubernetesc06082b1 reproduces a misuse of sync.WaitGroup that was fixed
// in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/06082b1bdf4c9ff93e5acf33da49f0b091a47d3e
//
// The goroutine map used by the volume controllers counted its running
// operations in a WaitGroup: Run called Add(1) and Wait called wg.Wait. An
// Add that takes the counter up from zero must happen before Wait, and
// nothing ordered a Run on an empty map against a concurrent Wait.
//
// want: data race on a WaitGroup
package main

import "sync"

type goRoutineMap struct {
	lock       sync.Mutex
	operations map[string]bool
	wg         sync.WaitGroup
}

func (grm *goRoutineMap) Run(operationName string) {
	grm.lock.Lock()
	defer grm.lock.Unlock()
	if grm.operations[operationName] {
		return
	}
	grm.operations[operationName] = true
	grm.wg.Add(1)
	go func() {
		defer grm.operationComplete(operationName)
	}()
}

func (grm *goRoutineMap) operationComplete(operationName string) {
	defer grm.wg.Done()
	grm.lock.Lock()
	defer grm.lock.Unlock()
	delete(grm.operations, operationName)
}

func (grm *goRoutineMap) Wait() { grm.wg.Wait() }

func main() {
	grm := &goRoutineMap{operations: map[string]bool{}}
	go grm.Run("attach")
	grm.Wait()
}
