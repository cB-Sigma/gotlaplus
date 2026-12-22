// want: panic: gave up
package main

import (
	"context"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result := make(chan int, 1)
	go func() { result <- 1 }()
	select {
	case <-result:
	case <-ctx.Done():
		if ctx.Err() == context.DeadlineExceeded {
			panic("gave up")
		}
	}
}
