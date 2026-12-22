// want: panic: runtime error: interface conversion
package main

func main() {
	var v any = "text"
	n := v.(int)
	_ = n
}
