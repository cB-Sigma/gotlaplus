package race

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func model(locked bool, second func(*Memory)) func() {
	return func() {
		m := New("x")
		mu := tla.NewMutex("mu")
		access := func(f func(*Memory)) {
			if locked {
				mu.Lock()
				defer mu.Unlock()
			}
			f(m)
		}
		var wg tla.WaitGroup
		wg.Go(func() { access((*Memory).Write) })
		wg.Go(func() { access(second) })
		wg.Wait()
	}
}

func TestRaces(t *testing.T) {
	for name, second := range map[string]func(*Memory){"write/write": (*Memory).Write, "write/read": (*Memory).Read} {
		res := tla.Run(model(false, second))
		if res.Violation == nil || res.Violation.Kind != tla.InvariantViolated {
			t.Errorf("%s: expected a race, got %+v", name, res)
		}
		tla.Check(t, model(true, second))
	}
}

func TestConcurrentReadsAreFine(t *testing.T) {
	tla.Check(t, func() {
		m := New("x")
		var wg tla.WaitGroup
		wg.Go(m.Read)
		wg.Go(m.Read)
		wg.Wait()
	})
}
