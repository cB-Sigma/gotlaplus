// Package kubernetesc79d3d79 models a race in the ResourceConsumer used by
// the autoscaling e2e tests.
//
//	Upstream: https://github.com/kubernetes/kubernetes/commit/79d3d795b512de861c01847fe75c4fc43d2d4f2d
//	Kind:     order violation (stopping goroutines without waiting for them)
//
// The consumer runs background goroutines that keep sending "consume"
// requests until they are told to stop through a channel. Pause and CleanUp
// signalled the stop and carried on at once, CleanUp with deleting the
// consumer's service and controller. A goroutine that had already decided to
// send its next request did so afterwards. The fix has each goroutine
// register in a WaitGroup, and Pause and CleanUp wait for it after
// signalling.
package kubernetesc79d3d79

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is the CPU consuming goroutine and a test that sets a load and then
// cleans up. With fixed true CleanUp waits for the goroutine to exit.
func Model(fixed bool) func() {
	return func() {
		cpu := tla.NewChan[int]("cpu", 0)
		stopCPU := tla.NewChan[int]("stopCPU", 0)
		stopWaitGroup := tla.NewWaitGroup("stopWaitGroup")
		deleted := tla.NewVar("consumer deleted", false)

		tla.GoNamed("makeConsumeCPURequests", func() {
			if fixed {
				stopWaitGroup.Add(1)
			}
			stopped := false
			// Two turns of the loop are enough; after that it only waits to
			// be stopped.
			for turn := 0; turn < 2 && !stopped; turn++ {
				sendRequest := false
				tla.Select(
					cpu.OnRecv(func(int, bool) {}),
					stopCPU.OnRecv(func(int, bool) { stopped = true }),
					// The sleep timer fired.
					tla.Default(func() { sendRequest = true }),
				)
				if sendRequest {
					tla.Assert(!deleted.Load(), "consume request sent after CleanUp deleted the consumer")
				}
			}
			for !stopped {
				tla.Select(
					cpu.OnRecv(func(int, bool) {}),
					stopCPU.OnRecv(func(int, bool) { stopped = true }),
				)
			}
			if fixed {
				stopWaitGroup.Done()
			}
		})

		// The constructor sets the initial load. The channel is unbuffered,
		// so the goroutine is in its loop once this returns.
		cpu.Send(100)

		// CleanUp
		stopCPU.Close()
		if fixed {
			stopWaitGroup.Wait()
		}
		deleted.Store(true)
	}
}
