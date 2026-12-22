// want: ok
package main

func main() {
	ch := make(chan int)
	done := make(chan bool)
	go func() {
		for v := range ch {
			if v < 0 {
				panic("negative")
			}
		}
		done <- true
	}()
	ch <- 1
	ch <- 2
	close(ch)
	<-done
}
