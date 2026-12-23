// moby36114 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/36114
//
// In the LCOW graph driver, hotAddVHDsAtStart holds the service VM's lock
// while it attaches disks. When one attach failed it rolled back by calling
// hotRemoveVHDsAtStart, which takes the same lock, and Go mutexes are not
// reentrant.
//
// want: deadlock
package main

import (
	"errors"
	"math/rand"
	"sync"
)

type serviceVM struct {
	sync.Mutex
	attachedVHDs int
}

// hotAddVHD stands for the call into the utility VM, which can fail.
func hotAddVHD() error {
	if rand.Intn(2) == 0 {
		return errors.New("hot add failed")
	}
	return nil
}

func (svm *serviceVM) hotAddVHDsAtStart(count int) error {
	svm.Lock()
	defer svm.Unlock()
	for i := 0; i < count; i++ {
		if err := hotAddVHD(); err != nil {
			svm.hotRemoveVHDsAtStart()
			return err
		}
		svm.attachedVHDs++
	}
	return nil
}

func (svm *serviceVM) hotRemoveVHDsAtStart() {
	svm.Lock()
	defer svm.Unlock()
	svm.attachedVHDs = 0
}

//F

func main() {
	svm := &serviceVM{}
	if err := svm.hotAddVHDsAtStart(2); err == nil {
		svm.hotRemoveVHDsAtStart()
	}
}
