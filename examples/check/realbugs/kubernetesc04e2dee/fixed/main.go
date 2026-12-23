// kubernetesc04e2dee reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/04e2deeb287f7d60372ed853a75acfff3668cedc
//
// The Azure cloud provider's GetZone took faultMutex, fetched the fault domain
// from the instance metadata service if it was not cached yet, and unlocked
// at the end of the function. When the fetch failed it returned the error
// straight away, with the mutex still held, so every later call blocked for
// ever.
// The fix unlocks with defer.
//
// want: ok
package main

import (
	"errors"
	"math/rand"
	"sync"
)

var (
	faultMutex  sync.Mutex
	faultDomain *string
)

// fetchFaultDomain asks the instance metadata service. The request can fail;
// that is up to the network.
func fetchFaultDomain() (*string, error) {
	if rand.Intn(2) == 0 {
		return nil, errors.New("metadata service unreachable")
	}
	domain := "1"
	return &domain, nil
}

func GetZone() (string, error) {
	faultMutex.Lock()
	defer faultMutex.Unlock()
	if faultDomain == nil {
		var err error
		faultDomain, err = fetchFaultDomain()
		if err != nil {
			return "", err
		}
	}
	zone := *faultDomain
	return zone, nil
}

func main() {
	// A caller that gets an error tries again.
	if _, err := GetZone(); err != nil {
		GetZone()
	}
}
