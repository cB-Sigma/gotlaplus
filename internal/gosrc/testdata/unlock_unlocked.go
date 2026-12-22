// want: panic: sync: unlock of unlocked mutex
package main

import "sync"

func main() {
	var mu sync.Mutex
	mu.Unlock()
}
