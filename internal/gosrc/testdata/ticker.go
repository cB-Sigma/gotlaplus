// want: ok
package main

import "time"

func main() {
	ticker := time.NewTicker(time.Second)
	done := make(chan bool)
	ticks := 0
	go func() {
		for ticks < 2 {
			<-ticker.C
			ticks++
		}
		done <- true
	}()
	<-done
	ticker.Stop()
	fired := make(chan bool, 1)
	t := time.AfterFunc(time.Second, func() { fired <- true })
	if !t.Stop() {
		<-fired
	}
}
