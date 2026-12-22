// want: ok
package main

import (
	"context"
	"errors"
	"sync"
)

func worker(ctx context.Context, jobs <-chan int, wg *sync.WaitGroup) {
	defer wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-jobs:
			if !ok {
				return
			}
		}
	}
}

type key struct{}

func main() {
	root := context.WithValue(context.Background(), key{}, "v")
	ctx, cancel := context.WithCancel(root)
	child, stop := context.WithCancel(ctx)
	defer stop()
	if ctx.Err() != nil || root.Err() != nil {
		panic("not cancelled yet")
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	wg.Add(1)
	go worker(child, jobs, &wg)
	jobs <- 1
	cancel()
	wg.Wait()
	if !errors.Is(child.Err(), context.Canceled) || ctx.Err() != context.Canceled {
		panic("cancelling a context cancels its children")
	}
	if child.Value(key{}) != "v" || child.Value("other") != nil {
		panic("values are inherited")
	}
}
