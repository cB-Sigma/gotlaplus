// cockroachcd5a604c reproduces a data race that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/commit/d5a604c99d9e9741f7f2242de204abde1b47c2d9
//
// BACKUP exports ranges from several goroutines, and each one appends the
// files it produced to a shared list under a mutex. Once a minute the
// goroutine that happens to notice writes a checkpoint. It decided to do so
// under the mutex but copied the file list only later, after unlocking,
// while the other goroutines were still appending.
// The fix takes the copy inside the critical section.
//
// want: ok
package main

import "sync"

type backupProgress struct {
	sync.Mutex
	files         []string
	checkpointDue bool
}

type BackupDescriptor struct {
	sync.Mutex
	Files []string
}

func (desc *BackupDescriptor) writeCheckpoint(files []string) {
	desc.Lock()
	desc.Files = files
	desc.Unlock()
}

func cloneFiles(files []string) []string {
	c := make([]string, len(files))
	copy(c, files)
	return c
}

func exportRange(mu *backupProgress, desc *BackupDescriptor, file string) {
	mu.Lock()
	mu.files = append(mu.files, file)
	// Claim the checkpoint so that only one goroutine writes it.
	doCheckpoint := mu.checkpointDue
	var checkpointFiles []string
	if doCheckpoint {
		mu.checkpointDue = false
		checkpointFiles = cloneFiles(mu.files)
	}
	mu.Unlock()

	if doCheckpoint {
		desc.writeCheckpoint(checkpointFiles)
	}
}

func main() {
	mu := &backupProgress{checkpointDue: true}
	desc := &BackupDescriptor{}

	var wg sync.WaitGroup
	for _, file := range []string{"1.sst", "2.sst"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			exportRange(mu, desc, file)
		}()
	}
	wg.Wait()
}
