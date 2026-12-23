// kubernetes39479 reproduces a send on a closed channel that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/39479
//
// The kubelet's podKiller started one goroutine per pod to kill, and each of
// them reported back on a result channel when it was done so the pod could
// be taken out of the "being killed" set. When the kubelet closed the pod
// killing channel, podKiller returned and its deferred close shut the result
// channel, while kill goroutines could still be running. Their report then
// hit a closed channel and the kubelet panicked. The fix removes the result
// channel: the set is guarded by a mutex and each kill goroutine deletes its
// own entry.
//
// want: ok
package main

import "sync"

type Kubelet struct {
	podKillingCh chan string
	killed       chan string
}

func (kl *Kubelet) killPod(pod string) {
	kl.killed <- pod
}

// podKiller launches a goroutine to kill a pod received from the channel if
// another goroutine isn't already in action.
func (kl *Kubelet) podKiller() {
	killing := map[string]bool{}
	// guard for the killing set
	var lock sync.Mutex
	for pod := range kl.podKillingCh {
		lock.Lock()
		exists := killing[pod]
		if !exists {
			killing[pod] = true
		}
		lock.Unlock()

		if !exists {
			go func(pod string) {
				kl.killPod(pod)
				lock.Lock()
				delete(killing, pod)
				lock.Unlock()
			}(pod)
		}
	}
}

func main() {
	kl := &Kubelet{
		podKillingCh: make(chan string, 1),
		killed:       make(chan string, 1),
	}
	go kl.podKiller()

	// The kubelet finds an unwanted pod, then shuts down.
	kl.podKillingCh <- "pod-1"
	close(kl.podKillingCh)
	<-kl.killed
}
