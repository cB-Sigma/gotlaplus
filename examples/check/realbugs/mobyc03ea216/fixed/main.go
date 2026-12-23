// mobyc03ea216 reproduces a deadlock that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/commit/03ea2166b66632ee7cdd824d7acd87b15c9bccb2
//
// To list a container, the daemon locks the container's state and then
// applies the filters. The exited filter compared the wanted codes with
// container.GetExitCode(), and that accessor locks the same state mutex.
// Go mutexes are not reentrant, so "docker ps --filter exited=N" hung on the
// first stopped container.
// The fix reads the ExitCode field directly, since the lock is already
// held.
//
// want: ok
package main

import "sync"

type State struct {
	sync.Mutex
	Running  bool
	ExitCode int
}

func (s *State) GetExitCode() int {
	s.Lock()
	res := s.ExitCode
	s.Unlock()
	return res
}

func (s *State) SetStopped(exitCode int) {
	s.Lock()
	s.Running = false
	s.ExitCode = exitCode
	s.Unlock()
}

type Container struct {
	State
}

// Containers is the ps handler with the filter exited=1, for the one
// container there is.
func Containers(container *Container, filtExited int) bool {
	container.Lock()
	defer container.Unlock()

	if container.Running {
		return false
	}
	return container.ExitCode == filtExited
}

func main() {
	container := &Container{State: State{Running: true}}

	// The monitor records that the container's process ended with status 1.
	go container.SetStopped(1)

	Containers(container, 1)
}
