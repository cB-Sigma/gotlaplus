// mobycab533f0 reproduces a data race that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/ab533f06510a14a023c056604f9520741073acd3
//
// The log copier runs one goroutine per source stream, stdout and stderr,
// and each calls the logger's Log method. The copier test's logger wrote
// every message through a single JSON encoder with no locking, so the two
// goroutines wrote to it at the same time.
//
// want: data race
package main

import "sync"

// Encoder stands for the json.Encoder and the buffer it writes to.
type Encoder struct {
	buf []string
}

func (e *Encoder) Encode(m string) {
	e.buf = append(e.buf, m)
}

type TestLoggerJSON struct {
	Encoder *Encoder
}

func (l *TestLoggerJSON) Log(m string) {
	l.Encoder.Encode(m)
}

func main() {
	jsonLog := &TestLoggerJSON{Encoder: &Encoder{}}
	var wg sync.WaitGroup
	// The copier: one goroutine per source.
	for _, src := range []string{"stdout", "stderr"} {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			jsonLog.Log(name)
		}(src)
	}
	wg.Wait()
}
