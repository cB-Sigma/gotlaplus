// moby27782 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/27782
//
// A JSON log follower reads file events from an fsnotify watcher. When the
// log watcher was closed, the follower called fileWatcher.Remove from the
// same select that reads the events. Remove waits on a condition variable
// until the watcher's reader goroutine has seen the kernel's IN_IGNORED
// event. If a write event arrived first, the reader goroutine was blocked
// sending it on the unbuffered events channel, and the only goroutine that
// reads that channel was the one stuck in Remove.
//
// want: deadlock
package main

import (
	"sync"
)

type inotifyEvent int

const (
	modified inotifyEvent = iota + 1 // the log file was written to
	ignored                          // the kernel confirms the watch is gone
)

// Watcher is the fsnotify watcher on top of the kernel's inotify queue.
type Watcher struct {
	inotify     chan inotifyEvent
	Events      chan inotifyEvent
	done        chan struct{}
	mu          sync.Mutex
	cv          *sync.Cond
	watchExists bool
}

func NewWatcher() *Watcher {
	w := &Watcher{
		inotify:     make(chan inotifyEvent, 2),
		Events:      make(chan inotifyEvent),
		done:        make(chan struct{}),
		watchExists: true,
	}
	w.cv = sync.NewCond(&w.mu)
	go w.readEvents()
	return w
}

// readEvents turns inotify events into channel sends until the watcher is
// closed.
func (w *Watcher) readEvents() {
	defer close(w.Events)
	for {
		var ev inotifyEvent
		select {
		case <-w.done:
			return
		case ev = <-w.inotify:
		}
		if ev == ignored {
			w.mu.Lock()
			w.watchExists = false
			w.cv.Broadcast()
			w.mu.Unlock()
			continue
		}
		select {
		case w.Events <- ev:
		case <-w.done:
			return
		}
	}
}

// Remove asks the kernel to drop the watch and waits until the reader
// goroutine has seen the confirmation.
func (w *Watcher) Remove() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.watchExists {
		return // can't remove non-existent watch
	}
	w.inotify <- ignored
	for w.watchExists {
		w.cv.Wait()
	}
}

func (w *Watcher) Close() {
	close(w.done)
}

func followLogs(fileWatcher *Watcher, watchClose chan struct{}) {
	defer fileWatcher.Close()
	for {
		select {
		case <-fileWatcher.Events:
			// Read the new log lines.
		case <-watchClose:
			fileWatcher.Remove()
			return
		}
	}
}

func main() {
	fileWatcher := NewWatcher()
	watchClose := make(chan struct{})

	// The container writes one more log line while all this happens.
	go func() {
		fileWatcher.inotify <- modified
	}()

	// The container is reset: its log driver closes every reader.
	go func() {
		close(watchClose)
	}()

	followLogs(fileWatcher, watchClose)
}
