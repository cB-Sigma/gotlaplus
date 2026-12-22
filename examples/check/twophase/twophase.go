// Two-phase commit with two participants and a coordinator.
// A participant that has voted yes gives up waiting after a timeout and
// aborts on its own, which breaks atomicity.
package main

import (
	"math/rand"
	"sync"
	"time"
)

var (
	states    [2]string // "working", "prepared", "committed" or "aborted"
	votes     [2]chan bool
	decisions [2]chan string
)

// Atomic says no participant commits while another aborts.
func Atomic() bool {
	return !((states[0] == "committed" || states[1] == "committed") &&
		(states[0] == "aborted" || states[1] == "aborted"))
}

func participant(i int, wg *sync.WaitGroup) {
	defer wg.Done()
	if rand.Intn(2) == 0 { // vote no
		states[i] = "aborted"
		votes[i] <- false
		return
	}
	states[i] = "prepared"
	votes[i] <- true
	select {
	case d := <-decisions[i]:
		if d == "commit" {
			states[i] = "committed"
		} else {
			states[i] = "aborted"
		}
	case <-time.After(time.Second):
		states[i] = "aborted" // the bug: it had already promised to commit
	}
}

func coordinator(wg *sync.WaitGroup) {
	defer wg.Done()
	all := true
	for i := 0; i < 2; i++ {
		if yes := <-votes[i]; !yes {
			all = false
		}
	}
	d := "abort"
	if all {
		d = "commit"
	}
	for i := 0; i < 2; i++ {
		decisions[i] <- d
	}
}

func main() {
	for i := 0; i < 2; i++ {
		states[i] = "working"
		votes[i] = make(chan bool, 1)
		decisions[i] = make(chan string, 1)
	}
	var wg sync.WaitGroup
	wg.Add(3)
	for i := 0; i < 2; i++ {
		go participant(i, &wg)
	}
	go coordinator(&wg)
	wg.Wait()
}
