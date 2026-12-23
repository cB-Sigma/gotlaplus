// moby27037 reproduces a data race that was fixed in Docker.
//
// Upstream: https://github.com/moby/moby/pull/27037
//
// The stats integration test started one goroutine per API version in a
// for i := 17; i <= 21; i++ loop, and each goroutine built its version
// string from i. Before Go 1.22 that was a single variable, so the loop's
// i++ raced with the goroutines reading it, and a goroutine could ask for a
// version other than its own. The fix passes i to the goroutine as an
// argument.
//
// want: ok
package main

import (
	"fmt"
	"sync"
)

// request stands for the stats request sent with the given API version.
func request(apiVersion string) {
	_ = apiVersion
}

func main() {
	var wg sync.WaitGroup
	// Before Go 1.22 the counter was one variable for the whole loop.
	var i int
	for i = 17; i <= 18; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			apiVersion := fmt.Sprintf("v1.%d", i)
			request(apiVersion)
		}(i)
	}
	wg.Wait()
}
