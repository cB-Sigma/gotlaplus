// want: panic: runtime error: invalid memory address or nil pointer dereference
package main

type shape interface{ area() int }

func main() {
	var s shape
	_ = s.area()
}
