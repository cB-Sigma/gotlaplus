// kubernetes82239 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/82239
//
// A persistent volume controller test handed its initial volume objects to
// the fake API server by pointer, so the controller under test worked on the
// very objects the test still held. While the controller's worker deep-copied
// a volume, reading its annotations map, the test body wrote to that same
// map.
// The fix gives the fake server a DeepCopy of each initial object.
//
// want: ok
package main

import "sync"

type PersistentVolume struct {
	Name        string
	Annotations map[string]string
}

func (in *PersistentVolume) DeepCopy() *PersistentVolume {
	out := &PersistentVolume{Name: in.Name, Annotations: map[string]string{}}
	for key, val := range in.Annotations {
		out.Annotations[key] = val
	}
	return out
}

type controller struct {
	volumes []*PersistentVolume
	phase   []*PersistentVolume
}

// volumeWorker syncs the volumes until it is told to stop. One pass is
// enough here.
func (ctrl *controller) volumeWorker(stopCh <-chan struct{}) {
	select {
	case <-stopCh:
		return
	default:
	}
	for _, volume := range ctrl.volumes {
		// updateVolumePhase works on a copy.
		ctrl.phase = append(ctrl.phase, volume.DeepCopy())
	}
}

func main() {
	volume := &PersistentVolume{
		Name:        "volume",
		Annotations: map[string]string{"pv.kubernetes.io/bound-by-controller": "yes"},
	}

	// The fake API server hands the initial objects to the controller.
	ctrl := &controller{}
	ctrl.volumes = append(ctrl.volumes, volume.DeepCopy())

	stopCh := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ctrl.volumeWorker(stopCh)
	}()

	// The test case then changes an annotation on its own object.
	volume.Annotations["pv.kubernetes.io/provisioned-by"] = "test"

	close(stopCh)
	wg.Wait()
}
