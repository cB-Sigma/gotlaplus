// want: panic: runtime error: invalid memory address or nil pointer dereference
package main

type node struct {
	next *node
	v    int
}

func main() {
	n := &node{v: 1}
	n = n.next
	n.v = 2
}
