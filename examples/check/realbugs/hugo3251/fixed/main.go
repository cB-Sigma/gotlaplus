// hugo3251 reproduces a deadlock that was fixed in Hugo.
//
// Upstream: https://github.com/gohugoio/hugo/pull/3251
//
// getJSON and getCSV serialise downloads per URL with a map of mutexes
// guarded by an RWMutex. URLLock took the write lock on the map, then locked
// the URL's mutex, and only then released the map. If another goroutine was
// downloading the same URL, URLLock waited for it with the map still
// write-locked, and that goroutine could not finish because URLUnlock needs
// a read lock on the map to find the mutex. The fix releases the map lock
// before locking the URL's mutex.
//
// want: ok
package main

import "sync"

type remoteLock struct {
	sync.RWMutex
	m map[string]*sync.Mutex
}

// URLLock locks an URL during download.
func (l *remoteLock) URLLock(url string) {
	var (
		lock *sync.Mutex
		ok   bool
	)
	l.Lock()
	if lock, ok = l.m[url]; !ok {
		lock = new(sync.Mutex)
		l.m[url] = lock
	}
	l.Unlock()
	lock.Lock()
}

// URLUnlock unlocks an URL when the download has finished.
func (l *remoteLock) URLUnlock(url string) {
	l.RLock()
	defer l.RUnlock()
	if um, ok := l.m[url]; ok {
		um.Unlock()
	}
}

func main() {
	remoteURLLock := &remoteLock{m: make(map[string]*sync.Mutex)}
	const url = "https://example.org/data.json"

	// Two templates fetch the same URL at once.
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			remoteURLLock.URLLock(url)
			// The download happens here.
			remoteURLLock.URLUnlock(url)
		}()
	}
	wg.Wait()
}
