// want: panic: b before a
package main

// The outcome depends on the order range visits the keys, which Go does not
// fix. Every order is tried, so the bad one is found.
func main() {
	last := ""
	for k := range map[string]bool{"a": true, "b": true} {
		if last == "b" && k == "a" {
			panic("b before a")
		}
		last = k
	}
}
