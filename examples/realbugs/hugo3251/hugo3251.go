// Package hugo3251 models a deadlock in Hugo's getJSON/getCSV remote fetch.
//
//	Upstream: https://github.com/gohugoio/hugo/pull/3251
//	Kind:     deadlock (waiting for one lock while holding another)
//
// Downloads are serialised per URL with a map of mutexes guarded by an
// RWMutex. URLLock took the write lock on the map, then locked the URL's
// mutex, and only then released the map. If another goroutine was in the
// middle of downloading the same URL, URLLock waited for it with the map
// still write-locked, and that goroutine could not finish because URLUnlock
// needs a read lock on the map to find the mutex. The fix releases the map
// lock before locking the URL's mutex.
package hugo3251

import "github.com/cB-Sigma/gotlaplus/tla"

// Model is two templates fetching the same URL at once. With fixed true the
// map lock is dropped before the URL lock is taken.
func Model(fixed bool) func() {
	return func() {
		mapLock := tla.NewRWMutex("remoteURLLock")
		// The single entry of the map: the mutex for the URL both fetch.
		urlMu := tla.NewMutex("url")

		urlLock := func() {
			mapLock.Lock()
			if fixed {
				mapLock.Unlock()
				urlMu.Lock()
				return
			}
			urlMu.Lock()
			mapLock.Unlock()
		}

		urlUnlock := func() {
			mapLock.RLock()
			urlMu.Unlock()
			mapLock.RUnlock()
		}

		var fetches tla.WaitGroup
		for i := 0; i < 2; i++ {
			fetches.Go(func() {
				urlLock()
				tla.Yield("download")
				urlUnlock()
			})
		}
		fetches.Wait()
	}
}
