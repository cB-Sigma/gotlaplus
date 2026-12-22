// want: data race on hits: caller1 writes
// callers: 2
// Package stats counts calls with no lock at all.
package stats

var hits int

func Hit() { hits++ }
