// Package ringbuffer is a fixed-size queue. There is no main: gotlaplus calls
// Push and Pop in every order and checks the rules after each call.
//
// The length is computed modulo the size, so it stays right when tail wraps.
package ringbuffer

const size = 3 // room for size-1 items

var (
	buf        [size]int
	head, tail int

	// A second queue that is obviously right, to compare against: the items
	// in order, shifted down on every Pop.
	model [size]int
	count int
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
	model[count] = v
	count++
}

func Pop() {
	if head == tail {
		return // empty
	}
	if buf[head] != model[0] {
		panic("Pop returned the wrong item")
	}
	head = (head + 1) % size
	for i := 1; i < count; i++ {
		model[i-1] = model[i]
	}
	count--
	model[count] = 0
	if length() != count {
		panic("length is wrong after Pop")
	}
}

// LengthMatches must hold between calls.
func LengthMatches() bool {
	return (tail-head+size)%size == count
}
