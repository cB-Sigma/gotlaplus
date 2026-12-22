// want: panic: runtime error: index out of range
package main

var xs = []int{1, 2}

func main() {
	i := 0
	for ; i < 3; i++ {
		xs[i] = 0
	}
}
