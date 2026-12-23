// want: ok
package main

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
)

type notFound struct{ name string }

func (e *notFound) Error() string { return e.name + " not found" }

type temporary interface{ Temporary() bool }

type timeout struct{}

func (timeout) Error() string   { return "timeout" }
func (timeout) Temporary() bool { return true }

func lookup(name string) error {
	if name == "slow" {
		return fmt.Errorf("lookup: %w", timeout{})
	}
	return fmt.Errorf("lookup %s: %w", name, &notFound{name})
}

type box[T any] struct{ v T }

func (b box[T]) String() string { return "box" }

type stringer interface{ String() string }

func grade(n int) string {
	out := ""
	switch {
	case n > 90:
		out += "A"
		fallthrough
	case n > 80:
		out += "B"
	case n > 70:
		out += "C"
	default:
		out += "F"
	}
	return out
}

func countdown(n int) int {
	steps := 0
loop:
	if n > 0 {
		n--
		steps++
		goto loop
	}
	return steps
}

type node struct{ id int }

func main() {
	err := lookup("x")
	var nf *notFound
	if !errors.As(err, &nf) || nf.name != "x" {
		panic("errors.As to a pointer type")
	}
	var tmp temporary
	if !errors.As(lookup("slow"), &tmp) || !tmp.Temporary() || errors.As(err, &tmp) {
		panic("errors.As to an interface")
	}
	if grade(95) != "AB" || grade(85) != "B" || grade(75) != "C" || grade(1) != "F" || countdown(3) != 3 {
		panic("fallthrough and goto")
	}
	a, b := &node{1}, &node{2}
	visits := map[*node]int{a: 1}
	visits[b]++
	visits[a]++
	if visits[a] != 2 || visits[b] != 1 || len(visits) != 2 {
		panic("pointer keys")
	}
	kinds := map[any]string{1: "int", "one": "string", true: "bool"}
	if kinds[1] != "int" || kinds["one"] != "string" || kinds[true] != "bool" || kinds[2] != "" {
		panic("interface keys")
	}
	people := []node{{3}, {1}, {2}}
	sort.Slice(people, func(i, j int) bool { return people[i].id < people[j].id })
	if people[0].id != 1 || people[2].id != 3 {
		panic("sort.Slice")
	}
	var buf bytes.Buffer
	buf.WriteString("hello ")
	buf.Write([]byte("world"))
	if buf.String() != "hello world" || !bytes.Contains(buf.Bytes(), []byte("lo w")) || !bytes.Equal(bytes.ToUpper([]byte("ab")), []byte("AB")) {
		panic("bytes")
	}
	var s stringer = box[int]{v: 1}
	if s.String() != "box" {
		panic("a generic type in an interface")
	}
}
