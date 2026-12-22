// want: invariant: NeverLong is false
// calls: 3
// Package journal appends to a slice on every call, so without a limit on
// the calls it never runs out of new states.
package journal

var entries []int

func Record(v int) { entries = append(entries, v) }

func NeverLong() bool { return len(entries) < 3 }
