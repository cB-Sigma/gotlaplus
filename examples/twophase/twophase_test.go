// Package twophase models two-phase commit over channels. A coordinator asks
// every participant to vote; if all vote yes it tells them to commit,
// otherwise to abort. The property is atomicity: it never happens that one
// participant has committed while another has aborted.
//
// The buggy variant has an impatient participant: after voting yes it may
// time out waiting for the decision and abort on its own. That breaks
// atomicity, because the coordinator may already have told the others to
// commit.
package twophase

import (
	"fmt"
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

type state string

const (
	working   state = "working"
	prepared  state = "prepared"
	committed state = "committed"
	aborted   state = "aborted"
)

type decision string

const (
	commit decision = "commit"
	abort  decision = "abort"
)

// Model runs one transaction across n participants. Any participant may vote
// no. With impatient true, a prepared participant may abort unilaterally.
func Model(n int, impatient bool) func() {
	return func() {
		states := make([]*tla.Var[state], n)
		votes := make([]*tla.Chan[bool], n)
		decisions := make([]*tla.Chan[decision], n)
		for i := 0; i < n; i++ {
			states[i] = tla.NewVar(fmt.Sprintf("p%d", i), working)
			votes[i] = tla.NewChan[bool](fmt.Sprintf("vote%d", i), 1)
			decisions[i] = tla.NewChan[decision](fmt.Sprintf("decision%d", i), 1)
		}

		tla.Invariant("atomicity: no commit alongside an abort", func() bool {
			var anyCommitted, anyAborted bool
			for _, s := range states {
				switch s.Load() {
				case committed:
					anyCommitted = true
				case aborted:
					anyAborted = true
				}
			}
			return !(anyCommitted && anyAborted)
		})

		var wg tla.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			tla.GoNamed(fmt.Sprintf("participant%d", i), func() {
				defer wg.Done()
				if !tla.Choose(true, false) { // vote no
					states[i].Store(aborted)
					votes[i].Send(false)
					return
				}
				states[i].Store(prepared)
				votes[i].Send(true)

				if impatient {
					timedOut := false
					tla.Select(
						decisions[i].OnRecv(func(d decision, _ bool) {
							if d == commit {
								states[i].Store(committed)
							} else {
								states[i].Store(aborted)
							}
						}),
						tla.Default(func() { timedOut = true }),
					)
					if timedOut {
						states[i].Store(aborted) // the bug
					}
					return
				}
				if d, _ := decisions[i].Recv(); d == commit {
					states[i].Store(committed)
				} else {
					states[i].Store(aborted)
				}
			})
		}

		wg.Add(1)
		tla.GoNamed("coordinator", func() {
			defer wg.Done()
			all := true
			for i := 0; i < n; i++ {
				if yes, _ := votes[i].Recv(); !yes {
					all = false
				}
			}
			d := abort
			if all {
				d = commit
			}
			for i := 0; i < n; i++ {
				decisions[i].Send(d)
			}
		})
		wg.Wait()
	}
}

func TestTwoPhaseCommitIsAtomic(t *testing.T) {
	res := tla.Check(t, Model(2, false))
	t.Logf("%d states, %d executions, %v", res.States, res.Transitions, res.Elapsed)
}

func TestImpatientParticipantBreaksAtomicity(t *testing.T) {
	res := tla.Run(Model(2, true))
	if res.Violation == nil || res.Violation.Kind != tla.InvariantViolated {
		t.Fatalf("expected an atomicity violation, got %+v", res)
	}
	t.Logf("found, as expected:\n%s", res.Violation.Format(res))
}
