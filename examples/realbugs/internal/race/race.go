// Package race lets a model say "this memory is accessed without
// synchronisation" and have the checker look for a data race on it.
//
// A real read or write is not atomic: it takes time, and another goroutine
// can be in the middle of its own access. Memory models that by making each
// access two steps, begin and end, and registering an invariant that a write
// never overlaps another access. If the model's locking really protects the
// memory, the invariant holds in every state; if some schedule lets two
// accesses overlap, the checker prints it.
package race

import "github.com/cB-Sigma/gotlaplus/tla"

// Memory is a piece of plain memory: a variable, a struct field, a map.
type Memory struct {
	readers *tla.Var[int]
	writers *tla.Var[int]
}

// New declares the memory and the invariant that it is never raced on. Call
// it at the top of the model, before starting goroutines.
func New(name string) *Memory {
	m := &Memory{
		readers: tla.NewVar(name+" readers", 0),
		writers: tla.NewVar(name+" writers", 0),
	}
	tla.Invariant("no data race on "+name, func() bool {
		w, r := m.writers.Load(), m.readers.Load()
		return w == 0 || (w == 1 && r == 0)
	})
	return m
}

func inc(v int) int { return v + 1 }
func dec(v int) int { return v - 1 }

// Read is an unsynchronised read.
func (m *Memory) Read() {
	m.readers.Update(inc)
	m.readers.Update(dec)
}

// Write is an unsynchronised write.
func (m *Memory) Write() {
	m.writers.Update(inc)
	m.writers.Update(dec)
}
