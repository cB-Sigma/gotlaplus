// cockroach9935 reproduces a deadlock that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/pull/9935
//
// Writing a log entry takes the logger's mutex. If the log file could not
// be created, the code called exit while still holding that mutex, and exit
// locks it again to flush, so the process hung instead of exiting.
// The fix unlocks the mutex before calling exit.
//
// want: ok
package main

import (
	"errors"
	"math/rand"
	"sync"
)

type loggingT struct {
	mu      sync.Mutex
	flushed bool
}

func (l *loggingT) createFile() error {
	if rand.Intn(2) == 0 {
		return errors.New("cannot create log file")
	}
	return nil
}

func (l *loggingT) exit(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// Flush and terminate.
	l.flushed = true
}

func (l *loggingT) outputLogEntry() {
	l.mu.Lock()
	if err := l.createFile(); err != nil {
		l.mu.Unlock()
		l.exit(err)
		return
	}
	l.mu.Unlock()
}

func main() {
	var logging loggingT
	logging.outputLogEntry()
}
