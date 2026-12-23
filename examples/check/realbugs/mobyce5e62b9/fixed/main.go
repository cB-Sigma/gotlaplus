// mobyce5e62b9 reproduces a data race that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/e5e62b96ce0d4eb3934a386b07203830f55e07ce
//
// The exec command store guards its map with a read-write mutex, but
// Commands returned the map itself. The daemon's garbage collection
// goroutine ranged over that map with no lock held while requests kept
// adding commands under the lock. The fix makes Commands return a copy taken
// under the read lock.
//
// want: ok
package main

import "sync"

type Config struct {
	ExitCode *int
}

type Store struct {
	commands map[string]*Config
	sync.RWMutex
}

func (e *Store) Commands() map[string]*Config {
	e.RLock()
	commands := make(map[string]*Config, len(e.commands))
	for id, config := range e.commands {
		commands[id] = config
	}
	e.RUnlock()
	return commands
}

func (e *Store) Add(id string, Config *Config) {
	e.Lock()
	e.commands[id] = Config
	e.Unlock()
}

// execCommandGC counts the exec commands that have exited.
func execCommandGC(execCommands *Store) int {
	cleaned := 0
	for _, config := range execCommands.Commands() {
		if config.ExitCode != nil {
			cleaned++
		}
	}
	return cleaned
}

func main() {
	execCommands := &Store{commands: make(map[string]*Config)}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		execCommands.Add("exec1", &Config{})
	}()
	go func() {
		defer wg.Done()
		execCommandGC(execCommands)
	}()
	wg.Wait()
}
