// Package moby25384 models a misplaced WaitGroup.Wait in Docker's plugin manager.
//
//	Upstream: https://github.com/moby/moby/pull/25384
//	Kind:     deadlock (Wait is called before all the goroutines are started)
//
// On start-up the plugin manager added one to a WaitGroup for every installed
// plugin and restored each plugin in its own goroutine. The call to Wait sat
// inside the loop, so with two or more plugins the first iteration waited for
// goroutines that had not been started yet. The fix moves Wait after the loop.
package moby25384

import (
	"fmt"

	"github.com/cB-Sigma/gotlaplus/tla"
)

const plugins = 2

// Model is the manager's init with two plugins installed. With fixed true
// the Wait happens after the loop.
func Model(fixed bool) func() {
	return func() {
		group := tla.NewWaitGroup("group")
		group.Add(plugins)
		for i := 0; i < plugins; i++ {
			tla.GoNamed(fmt.Sprintf("restore%d", i), func() {
				// Restore the plugin, then report.
				group.Done()
			})
			if !fixed {
				group.Wait()
			}
		}
		if fixed {
			group.Wait()
		}
	}
}
