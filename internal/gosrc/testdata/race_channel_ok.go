// want: ok
package main

var data int

// The channel orders the write before the read, so this is not a race.
func main() {
	ready := make(chan bool)
	go func() {
		data = 42
		ready <- true
	}()
	<-ready
	if data != 42 {
		panic("wrong")
	}
}
