// want: panic: both
package main

func main() {
	a := make(chan int)
	b := make(chan int)
	go func() { a <- 1 }()
	go func() { b <- 2 }()
	sum := 0
	for i := 0; i < 2; i++ {
		select {
		case v := <-a:
			sum += v
		case v, ok := <-b:
			if ok {
				sum += v
			}
		}
	}
	if sum == 3 {
		panic("both")
	}
}
