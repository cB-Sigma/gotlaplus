// want: panic: runtime error: integer divide by zero
package main

func main() {
	a, b := 4, 0
	_ = a / b
}
