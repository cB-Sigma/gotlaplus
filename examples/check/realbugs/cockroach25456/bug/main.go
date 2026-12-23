// cockroach25456 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/25456
//
// When a consistency check failed, the consistency queue wanted to know
// whether the store was shutting down, to decide if the error was worth
// logging. It asked by receiving from the stopper's quiesce channel, which
// blocks until the store really is shutting down, so the queue stopped
// processing after the first failed check.
//
// want: deadlock
package main

import (
	"errors"
	"math/rand"
)

func checkConsistency() error {
	if rand.Intn(2) == 0 {
		return errors.New("replicas are inconsistent")
	}
	return nil
}

func process(shouldQuiesce chan struct{}) error {
	if err := checkConsistency(); err != nil {
		<-shouldQuiesce
		return nil
	}
	return nil
}

func main() {
	shouldQuiesce := make(chan struct{})
	processed := make(chan struct{})

	go func() {
		for replica := 0; replica < 2; replica++ {
			_ = process(shouldQuiesce)
		}
		close(processed)
	}()

	// The store only shuts down after the queue has done its work.
	<-processed
	close(shouldQuiesce)
}
