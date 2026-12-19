// Package kubernetes70892 models a data race fixed in the Kubernetes
// scheduler.
//
//	Upstream: https://github.com/kubernetes/kubernetes/pull/70892
//	Kind:     data race (workers replace a shared slice while others read it)
//
// PrioritizeNodes scored nodes in parallel, one piece of work per node. A
// worker may only write its own node's slot results[i][index]. For old-style
// priority functions, which score all nodes at once, the worker instead
// checked whether results[i] had been filled in and if not replaced the whole
// of results[i]. Several workers did that check and replacement at the same
// time. The fix runs the old-style functions in a separate parallel pass with
// one piece of work per priority function, and leaves the per-node pass to
// write only results[i][index].
package kubernetes70892

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

const (
	nodes   = 2
	workers = 2

	// Two priority configs: one old-style function and one map function.
	oldStyle = 0
	mapStyle = 1
	configs  = 2
)

// parallelize hands the pieces 0..pieces-1 to a pool of workers and waits
// for them, like workqueue.ParallelizeUntil.
func parallelize(name string, pieces int, doWorkPiece func(piece int)) {
	toProcess := tla.NewChan[int](name+" pieces", pieces)
	for i := range pieces {
		toProcess.Send(i)
	}
	toProcess.Close()

	wg := tla.NewWaitGroup(name + " workers")
	for range min(workers, pieces) {
		wg.Go(func() {
			for piece := range toProcess.All() {
				doWorkPiece(piece)
			}
		})
	}
	wg.Wait()
}

// Model is one call to PrioritizeNodes. With fixed true the old-style
// function runs in its own pass, as in the upstream patch.
func Model(fixed bool) func() {
	return func() {
		// results[i] is a slice header; results[mapStyle][index] is one
		// element of the slice it points to.
		var results [configs]*race.Memory
		results[oldStyle] = race.New("results[0]")
		results[mapStyle] = race.New("results[1]")
		var mapScores [nodes]*race.Memory
		mapScores[0] = race.New("results[1][0]")
		mapScores[1] = race.New("results[1][1]")

		// Whether the old-style function has filled in results[0] yet.
		// It is the value a worker sees when it reads results[0][0].Host.
		filled := tla.NewVar("results[0] filled", false)

		if fixed {
			parallelize("config", configs, func(i int) {
				if i == oldStyle {
					results[i].Write() // results[i] = priorityConfig.Function(...)
					filled.Store(true)
				}
			})
		}

		parallelize("node", nodes, func(index int) {
			for i := range configs {
				if i == oldStyle {
					if fixed {
						continue
					}
					// Make sure the old-style function only runs once.
					results[i].Read()
					if !filled.Load() {
						results[i].Write()
						filled.Store(true)
					}
					continue
				}
				results[i].Read()
				mapScores[index].Write() // results[i][index] = Map(...)
			}
		})
	}
}
