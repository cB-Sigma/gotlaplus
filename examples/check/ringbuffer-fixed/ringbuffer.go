// Package ringbuffer is a fixed-size queue. There is no main: gotlaplus calls
// Push and Pop in every order and checks the rules after each call.
//
// The length is computed modulo the size, so it stays right when tail wraps.
package ringbuffer

const size = 3 // room for size-1 items

var (
	buf        [size]int
	head, tail int
	model      []int // what a correct queue would hold
)

func length() int {
	return (tail - head + size) % size
}

func Push(v int) {
	if (tail+1)%size == head {
		return // full
	}
	buf[tail] = v
	tail = (tail + 1) % size
	model = append(model, v)
}

func Pop() {
	if head == tail {
		return // empty
	}
	if buf[head] != model[0] {
		panic("Pop returned the wrong item")
	}
	head = (head + 1) % size
	model = model[1:]
	if length() != len(model) {
		panic("length is wrong after Pop")
	}
}

// LengthMatches must hold between calls.
func LengthMatches() bool {
	return (tail-head+size)%size == len(model)
}
