// Package philosophers is the dining philosophers problem. Each philosopher
// picks up the fork on the left, then the one on the right. If all of them
// hold their left fork at once, nobody can eat: a deadlock. Making one
// philosopher pick up the forks in the opposite order breaks the cycle.
package philosophers

import (
	"fmt"
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

// Table seats n philosophers who each eat once. With ordered true, forks are
// always taken lowest-numbered first.
func Table(n int, ordered bool) func() {
	return func() {
		forks := make([]*tla.Mutex, n)
		for i := range forks {
			forks[i] = tla.NewMutex(fmt.Sprintf("fork%d", i))
		}
		meals := tla.NewVar("meals", 0)

		var wg tla.WaitGroup
		for i := 0; i < n; i++ {
			first, second := i, (i+1)%n
			if ordered && first > second {
				first, second = second, first
			}
			wg.Add(1)
			tla.GoNamed(fmt.Sprintf("phil%d", i), func() {
				defer wg.Done()
				forks[first].Lock()
				forks[second].Lock()
				meals.Update(func(m int) int { return m + 1 })
				forks[second].Unlock()
				forks[first].Unlock()
			})
		}
		wg.Wait()
		tla.Assert(meals.Load() == n, "only %d of %d philosophers ate", meals.Load(), n)
	}
}

func TestNaiveTableDeadlocks(t *testing.T) {
	res := tla.Run(Table(3, false))
	if res.Violation == nil || res.Violation.Kind != tla.Deadlock {
		t.Fatalf("expected a deadlock, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}

func TestOrderedForksNeverDeadlock(t *testing.T) {
	res := tla.Check(t, Table(3, true))
	t.Logf("%d states, %d executions, %v", res.States, res.Transitions, res.Elapsed)
}
