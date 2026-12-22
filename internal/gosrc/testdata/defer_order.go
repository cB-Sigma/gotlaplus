// want: ok
package main

var log []int

func record(n int) { log = append(log, n) }

func work() (result int) {
	defer record(1)
	defer record(2)
	for i := 0; i < 2; i++ {
		defer record(10 + i)
	}
	return 5
}

func main() {
	if work() != 5 {
		panic("wrong result")
	}
	if len(log) != 4 || log[0] != 11 || log[1] != 10 || log[2] != 2 || log[3] != 1 {
		panic("defers ran in the wrong order")
	}
}
