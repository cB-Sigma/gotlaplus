// moby22941 reproduces a data race that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/22941
//
// A daemon test looped over request/response pairs and, for each, started a
// goroutine that wrote pair[0] to one end of a pipe. The closure referred to
// the loop variable itself, which before Go 1.22 was one variable shared by
// all iterations, and the loop did not wait for the goroutine before moving
// on. The next iteration could then assign pair while the goroutine was
// reading it. The fix passes pair[0] to the goroutine as an argument.
//
// want: ok
package main

import "sync"

// pipe stands for the client end of the connection.
type pipe struct {
	mu      sync.Mutex
	written []string
}

func (p *pipe) Write(s string) {
	p.mu.Lock()
	p.written = append(p.written, s)
	p.mu.Unlock()
}

func main() {
	client := &pipe{}
	cases := [][2]string{
		{"GET /v1.99/version", "400 Bad Request"},
		{"GET /v1.12/version", "200 OK"},
	}

	// Before Go 1.22 the range statement assigned to one shared variable.
	var pair [2]string
	for i := 0; i < len(cases); i++ {
		pair = cases[i]
		go func(req string) {
			client.Write(req)
		}(pair[0])
	}
}
