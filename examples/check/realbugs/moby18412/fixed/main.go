// moby18412 reproduces a data race that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/18412
//
// The integration test helper RunCommandWithOutputForDuration waited for a
// command in a goroutine, and that goroutine stored the exit code straight
// into the function's named result before reporting on a channel. When the
// timeout won, the function returned and its caller read the exit code while
// the goroutine could still be writing it. The goroutine was also stuck for
// ever on its unbuffered send. The fix sends the exit code and error
// together over a channel with a buffer of one, and only the function itself
// assigns its results.
//
// want: ok
package main

import "time"

type exitInfo struct {
	exitErr  error
	exitCode int
}

// wait stands for cmd.Wait and working out the exit code.
func wait() (int, error) {
	return 1, nil
}

func RunCommandWithOutputForDuration(duration time.Duration) (exitCode int, timedOut bool, err error) {
	done := make(chan exitInfo, 1)
	go func() {
		info := exitInfo{}
		info.exitCode, info.exitErr = wait()
		done <- info
	}()

	select {
	case <-time.After(duration):
		timedOut = true
	case info := <-done:
		err = info.exitErr
		exitCode = info.exitCode
	}
	return
}

func main() {
	exitCode, _, _ := RunCommandWithOutputForDuration(time.Second)
	_ = exitCode
}
