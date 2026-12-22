// want: panic: runtime error: invalid memory address or nil pointer dereference
package main

func main() {
	var f func()
	f()
}
