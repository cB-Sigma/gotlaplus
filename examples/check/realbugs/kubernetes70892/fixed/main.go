// kubernetes70892 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/pull/70892
//
// The scheduler's PrioritizeNodes scored nodes in parallel, one piece of work
// per node. A worker may only write its own node's slot results[i][index].
// For old-style priority functions, which score all nodes at once, the worker
// instead checked whether results[i] had been filled in and if not replaced
// the whole of results[i]. Several workers did that check and replacement at
// the same time.
// The fix runs the old-style functions in a separate parallel pass with one
// piece of work per priority function.
//
// want: ok
package main

import "sync"

type HostPriority struct {
	Host  string
	Score int
}

type PriorityConfig struct {
	// OldStyle is true for a priority function that scores all nodes at once
	// (Function != nil upstream); otherwise the config has a Map function.
	OldStyle bool
}

// Function is an old-style priority function.
func Function(nodes []string) []HostPriority {
	result := make([]HostPriority, len(nodes))
	for i := range nodes {
		result[i] = HostPriority{Host: nodes[i], Score: 1}
	}
	return result
}

// Map scores a single node.
func Map(node string) HostPriority {
	return HostPriority{Host: node, Score: 2}
}

// Parallelize hands the pieces 0..pieces-1 to a pool of workers and waits for
// them.
func Parallelize(workers, pieces int, doWorkPiece func(piece int)) {
	toProcess := make(chan int, pieces)
	for i := 0; i < pieces; i++ {
		toProcess <- i
	}
	close(toProcess)

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for piece := range toProcess {
				doWorkPiece(piece)
			}
		}()
	}
	wg.Wait()
}

func PrioritizeNodes(nodes []string, priorityConfigs []PriorityConfig) [][]HostPriority {
	results := make([][]HostPriority, len(priorityConfigs))
	for i := range priorityConfigs {
		if !priorityConfigs[i].OldStyle {
			results[i] = make([]HostPriority, len(nodes))
		}
	}

	Parallelize(2, len(priorityConfigs), func(i int) {
		if priorityConfigs[i].OldStyle {
			results[i] = Function(nodes)
		}
	})

	Parallelize(2, len(nodes), func(index int) {
		for i := range priorityConfigs {
			if priorityConfigs[i].OldStyle {
				continue
			}
			results[i][index] = Map(nodes[index])
		}
	})
	return results
}

func main() {
	nodes := []string{"node-a", "node-b"}
	priorityConfigs := []PriorityConfig{{OldStyle: true}, {OldStyle: false}}
	PrioritizeNodes(nodes, priorityConfigs)
}
