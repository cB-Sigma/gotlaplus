// moby18412 reproduces a data race that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/18412
//
// The integration test helper RunCommandWithOutputForDuration waited for a
// command in a goroutine, and that goroutine stored the exit code straight
// into the function's named result before reporting on a channel. When the
// timeout won, the function returned and its caller read the exit code while
// the goroutine could still be writing it. The goroutine was also stuck for
// ever on its unbuffered send.
//
// want: data race
package main

import "time"

// wait stands for cmd.Wait and working out the exit code.
func wait() (int, error) {
	return 1, nil
}

func RunCommandWithOutputForDuration(duration time.Duration) (exitCode int, timedOut bool, err error) {
	done := make(chan error)
	go func() {
		exitCode, err = wait()
		done <- err
	}()

	select {
	case <-time.After(duration):
		timedOut = true
	case <-done:
	}
	return
}

func main() {
	exitCode, _, _ := RunCommandWithOutputForDuration(time.Second)
	_ = exitCode
}
