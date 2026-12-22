// want: panic: send on closed channel
package main

func main() {
	ch := make(chan int, 1)
	close(ch)
	ch <- 1
}
