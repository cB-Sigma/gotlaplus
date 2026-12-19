// Package kubernetes82239 models a data race fixed in a Kubernetes
// persistent volume controller test.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/82239
//	Kind:     data race (test and controller share an object that should have been copied)
//
// The test handed its initial volume objects to the fake API server and
// watch by pointer, so the controller under test worked on the very objects
// the test still held. While the controller's worker deep-copied a volume,
// reading its annotations map, the test body wrote to that same map. The
// fix gives the fake server a DeepCopy of each initial object, so the test
// and the controller no longer share memory.
package kubernetes82239

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is one test case. With fixed true the controller is given a copy of
// the test's volume, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		testVolume := race.New("test volume annotations")
		controllerVolume := testVolume
		if fixed {
			// volume = volume.DeepCopy()
			controllerVolume = race.New("copied volume annotations")
			testVolume.Read()
			controllerVolume.Write()
		}

		stop := tla.NewChan[struct{}]("stop", 0)
		workerDone := tla.NewWaitGroup("worker")
		workerDone.Go(func() {
			// The volume worker syncs the volume until it is told to stop.
			// One pass is enough here.
			stopped := false
			tla.Select(
				stop.OnRecv(func(struct{}, bool) { stopped = true }),
				tla.Default(func() {}),
			)
			if stopped {
				return
			}
			controllerVolume.Read() // updateVolumePhase: volume.DeepCopy()
		})

		// The test case then changes an annotation on its own object.
		testVolume.Write()

		stop.Close()
		workerDone.Wait()
	}
}
