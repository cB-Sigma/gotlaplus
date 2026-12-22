// want: ok
package main

func main() {
	ch := make(chan int, 1)
	sent := 0
	for i := 0; i < 3; i++ {
		select {
		case ch <- i:
			sent++
		default:
		}
	}
	if sent != 1 {
		panic("the buffer holds one")
	}
	select {
	case v := <-ch:
		if v != 0 {
			panic("wrong value")
		}
	default:
		panic("nothing to receive")
	}
}
