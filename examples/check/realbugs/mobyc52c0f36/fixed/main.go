// mobyc52c0f36 reproduces a send on a closed channel that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/52c0f36f7b7aa794932fa41dfe50dc85f78e6146
//
// When following a log, the journald reader's readLogs started a worker that
// keeps sending journal entries on the watcher's message channel. readLogs
// itself closed that channel when it returned. Once the client stopped
// following, readLogs returned while the worker could still be in the middle
// of an entry, and the worker's next send hit a closed channel. The fix
// leaves the close to the worker when a follower was started.
//
// want: ok
package main

type LogWatcher struct {
	Msg chan string
}

func followJournal(logWatcher *LogWatcher, pipeClosed chan struct{}) {
	defer close(logWatcher.Msg)
	// wait_for_data_or_close: is there data, or were we told to stop?
	select {
	case <-pipeClosed:
		return
	default:
	}
	logWatcher.Msg <- "journal entry"
}

func readLogs(logWatcher *LogWatcher) {
	pipeClosed := make(chan struct{})
	go followJournal(logWatcher, pipeClosed)
	// The client has closed the watcher. Tell the follower and return.
	close(pipeClosed)
}

func main() {
	logWatcher := &LogWatcher{Msg: make(chan string)}
	go func() {
		for range logWatcher.Msg {
		}
	}()
	readLogs(logWatcher)
}
