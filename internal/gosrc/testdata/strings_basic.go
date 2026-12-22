// want: ok
package main

import "fmt"

type level string

const (
	low  level = "low"
	high level = "high"
)

func initials(words []string) string {
	out := ""
	for _, w := range words {
		if len(w) > 0 {
			out += string(w[0])
		}
	}
	return out
}

func reverse(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

func main() {
	s := "hello, world"
	if s[0] != 'h' || s[7:] != "world" || len(s) != 12 || s[:5]+"!" != "hello!" {
		panic("indexing and slicing")
	}
	if !("apple" < "banana") || "b" <= "a" || "ab" < "a" || !("a" < "ab") || "same" > "same" {
		panic("ordering")
	}
	if initials([]string{"go", "", "tla"}) != "gt" || reverse("abc") != "cba" {
		panic("bytes")
	}
	count := 0
	for i, c := range "aXbX" {
		if c == 'X' {
			count += i
		}
	}
	if count != 4 {
		panic("range over a string")
	}
	lv := low
	if lv == high || fmt.Sprintf("%s-%d-%v-%q", lv, -42, true, "q") != `low--42-true-"q"` {
		panic("formatting")
	}
	names := map[string]int{"x": 1}
	names["y"+"z"] = 2
	if names["yz"] != 2 || names[string([]byte{'x'})] != 1 {
		panic("string keys")
	}
}
