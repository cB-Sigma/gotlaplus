// want: panic: gave up
package main

import "time"

func main() {
	result := make(chan int, 1)
	go func() { result <- 1 }()
	select {
	case <-result:
	case <-time.After(time.Second):
		panic("gave up")
	}
}
