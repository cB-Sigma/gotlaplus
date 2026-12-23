// cockroach35501 reproduces a data race that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/35501
//
// validateChecks started one goroutine per check constraint from inside a
// "for _, c := range checks" loop, and each goroutine used c.Name. In the Go
// of the time all iterations shared one variable c, so the loop overwrote it
// for the next check while the goroutines of earlier iterations were reading
// it, and a goroutine could validate the wrong constraint.
//
// want: data race
package main

import "sync"

type CheckConstraint struct {
	Name string
}

func validateCheckInTxn(name *string) int {
	return len(*name)
}

func validateChecks(checks []CheckConstraint) {
	var grp sync.WaitGroup
	// Before Go 1.22 a range loop had a single variable for all of its
	// iterations. That variable is written out here.
	var c CheckConstraint
	for i := range checks {
		c = checks[i]
		grp.Add(1)
		go func() {
			defer grp.Done()
			validateCheckInTxn(&c.Name)
		}()
	}
	grp.Wait()
}

func main() {
	validateChecks([]CheckConstraint{{Name: "check_a"}, {Name: "check_b"}})
}
