// want: panic: close of closed channel
package main

func main() {
	ch := make(chan int)
	go func() { close(ch) }()
	go func() { close(ch) }()
	<-ch
	<-ch
}
