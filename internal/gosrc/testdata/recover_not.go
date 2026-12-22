// want: panic: boom
package main

func work() {
	defer func() { _ = recover() }()
}

// The recover belongs to another function, so this panic is not stopped.
func main() {
	work()
	panic("boom")
}
