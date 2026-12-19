// Package cockroachcd5a604c models a data race fixed in CockroachDB's
// BACKUP.
//
//	Upstream: https://github.com/cockroachdb/cockroach/commit/d5a604c99d9e9741f7f2242de204abde1b47c2d9
//	Kind:     data race (a slice copied after the lock that guards it was released)
//
// BACKUP exports ranges from several goroutines, and each one appends the
// files it produced to a shared list under a mutex. Once a minute the
// goroutine that happens to notice writes a checkpoint. It decided to do so
// under the mutex but copied the file list only later, after unlocking,
// while the other goroutines were still appending. The fix takes the copy
// inside the critical section.
package cockroachcd5a604c

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is two export workers, with a checkpoint due. With fixed true the
// file list is copied while the mutex is still held.
func Model(fixed bool) func() {
	return func() {
		files := race.New("mu.files")
		mu := tla.NewMutex("backup progress")
		descMu := tla.NewMutex("backup descriptor")
		checkpointDue := tla.NewVar("checkpoint due", true)

		var workers tla.WaitGroup
		for i := 0; i < 2; i++ {
			workers.Go(func() {
				mu.Lock()
				files.Write() // append this range's files
				// Claim the checkpoint so that only one worker writes it.
				doCheckpoint := checkpointDue.Load()
				if doCheckpoint {
					checkpointDue.Store(false)
					if fixed {
						files.Read() // copy for the checkpoint
					}
				}
				mu.Unlock()

				if doCheckpoint {
					descMu.Lock()
					if !fixed {
						files.Read() // copy for the checkpoint
					}
					descMu.Unlock()
				}
			})
		}
		workers.Wait()
	}
}
