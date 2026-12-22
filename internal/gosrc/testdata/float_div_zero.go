// want: panic: runtime error: floating-point division by zero
package main

func main() {
	x, y := 1.0, 0.0
	_ = x / y
}
