// mobyc58befe3 reproduces a deadlock that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/58befe3081726ef74ea09198cd9488fb42c51f51
//
// CmdStream runs a command and returns its standard output as a stream. One
// goroutine copied stdout to the caller until end of file and only then read
// stderr. A command that wrote more to stderr than the pipe buffer holds
// blocked in that write, so it never closed stdout, and the goroutine never
// got to stderr. The fix reads stderr in a second goroutine that hands the
// collected text over on a channel.
//
// want: ok
package main

// command writes two chunks to stderr and then one to stdout. Exiting closes
// the write ends of both pipes.
func command(stdout, stderr chan string, exited chan struct{}) {
	stderr <- "warning 1"
	stderr <- "warning 2"
	stdout <- "hello"
	close(stderr)
	close(stdout)
	close(exited)
}

func readAll(pipe chan string) string {
	text := ""
	for chunk := range pipe {
		text += chunk
	}
	return text
}

func CmdStream() chan string {
	// The pipe buffers hold one chunk each.
	stdout := make(chan string, 1)
	stderr := make(chan string, 1)
	exited := make(chan struct{})
	pipeW := make(chan string)
	errChan := make(chan string)
	go command(stdout, stderr, exited)
	go func() {
		errChan <- readAll(stderr)
	}()
	go func() {
		for chunk := range stdout {
			pipeW <- chunk
		}
		<-errChan
		<-exited // cmd.Wait()
		close(pipeW)
	}()
	return pipeW
}

func main() {
	// The caller reads the stream to its end.
	for range CmdStream() {
	}
}
