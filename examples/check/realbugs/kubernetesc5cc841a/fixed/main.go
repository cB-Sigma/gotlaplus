// kubernetesc5cc841a reproduces a deadlock that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/5cc841a337fe2a8bcfe29450a6bc4650d9e348c2
//
// The scheduler's podFitsOnNode locked the equivalence cache before looking
// up a predicate result and unlocked it at the bottom of the loop body. When
// the cached entry was invalid it ran the predicate itself, and if the
// predicate returned an error the function returned from the middle of the
// loop without unlocking. Everything that needed the cache after that waited
// for ever. The fix wraps the locked section in an inline function and
// unlocks with defer.
//
// want: ok
package main

import (
	"errors"
	"math/rand"
	"sync"
)

type EquivalenceCache struct {
	sync.Mutex
	algorithmCache map[string]bool
}

// predicate is one fit predicate; whether it fails is up to the predicate.
func predicate() (bool, error) {
	if rand.Intn(2) == 0 {
		return false, errors.New("predicate failed")
	}
	return true, nil
}

func podFitsOnNode(ecache *EquivalenceCache, predicateKeys []string) (bool, error) {
	for _, predicateKey := range predicateKeys {
		var fit bool
		var err error
		func() {
			ecache.Lock()
			defer ecache.Unlock()
			var cached bool
			fit, cached = ecache.algorithmCache[predicateKey]
			if !cached {
				fit, err = predicate()
				if err != nil {
					return
				}
				ecache.algorithmCache[predicateKey] = fit
			}
		}()
		if err != nil {
			return false, err
		}
		if !fit {
			return false, nil
		}
	}
	return true, nil
}

func main() {
	ecache := &EquivalenceCache{algorithmCache: map[string]bool{}}

	// An event handler invalidates the cached predicates for a node.
	go func() {
		ecache.Lock()
		delete(ecache.algorithmCache, "PodFitsResources")
		ecache.Unlock()
	}()

	// The scheduling loop looks at two pods.
	podFitsOnNode(ecache, []string{"PodFitsResources"})
	podFitsOnNode(ecache, []string{"PodFitsResources"})
}
