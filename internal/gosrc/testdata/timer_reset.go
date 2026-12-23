// want: ok
package main

import "time"

func main() {
	timeout := time.After(10 * time.Minute) // a channel, kept in a variable
	t := time.NewTimer(3 * time.Second)
	if !t.Stop() {
		<-t.C // drain, as the documentation says to
	}
	t.Reset(time.Second)
	<-t.C
	<-timeout
	queue := make(chan int, 2)
	queue <- 1
	if len(queue) != 1 || cap(queue) != 2 {
		panic("len and cap of a channel")
	}
	var none chan int
	if len(none) != 0 {
		panic("len of a nil channel")
	}
}
