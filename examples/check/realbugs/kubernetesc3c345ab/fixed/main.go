// kubernetesc3c345ab reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/3c345abafd024853d8ff0fb332db6076cfc610c5
//
// The fake volume plugin appends to its Attachers slice, under its lock,
// every time the attach/detach reconciler asks it for a new attacher. The
// test's wait helpers read that slice directly from the struct field, without
// the lock, while the reconciler goroutine was still running. The fix adds
// GetAttachers, which takes the read lock, and makes the test use it.
//
// want: ok
package main

import "sync"

type FakeVolumePlugin struct {
	sync.RWMutex
	Attachers []string
}

func (plugin *FakeVolumePlugin) NewAttacher() {
	plugin.Lock()
	defer plugin.Unlock()
	plugin.Attachers = append(plugin.Attachers, "attacher")
}

func (plugin *FakeVolumePlugin) GetAttachers() []string {
	plugin.RLock()
	defer plugin.RUnlock()
	return plugin.Attachers
}

func waitForAttachCallCount(expected int, plugin *FakeVolumePlugin) bool {
	return len(plugin.GetAttachers()) == expected
}

func main() {
	plugin := &FakeVolumePlugin{}
	// The reconciler.
	go plugin.NewAttacher()
	waitForAttachCallCount(1, plugin)
}
