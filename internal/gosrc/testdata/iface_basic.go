// want: ok
package main

import (
	"errors"
	"fmt"
	"strconv"
)

type shape interface{ area() int }

type square struct{ side int }

func (s square) area() int { return s.side * s.side }

type rect struct{ w, h int }

func (r *rect) area() int { return r.w * r.h }

func (r *rect) grow() { r.w++ }

var errNotFound = errors.New("not found")

type codeError struct{ code int }

func (e codeError) Error() string { return "code " + strconv.Itoa(e.code) }

func find(id int) (string, error) {
	switch id {
	case 1:
		return "one", nil
	case 2:
		return "", codeError{code: 42}
	}
	return "", fmt.Errorf("find %d: %w", id, errNotFound)
}

func describe(v any) string {
	switch x := v.(type) {
	case nil:
		return "nil"
	case int:
		return fmt.Sprintf("int %d", x)
	case string:
		return "string " + x
	case shape:
		return "shape"
	default:
		return "other"
	}
}

func main() {
	shapes := []shape{square{2}, &rect{2, 3}}
	total := 0
	for _, s := range shapes {
		total += s.area()
	}
	if total != 10 {
		panic("areas")
	}
	if r, ok := shapes[1].(*rect); !ok || r.h != 3 {
		panic("assert to a pointer")
	} else {
		r.grow()
	}
	if shapes[1].area() != 9 {
		panic("the interface holds the pointer, not a copy")
	}
	if _, ok := shapes[0].(*rect); ok {
		panic("a square is not a rect")
	}

	if name, err := find(1); err != nil || name != "one" {
		panic("find 1")
	}
	_, err := find(2)
	if err == nil || err.Error() != "code 42" {
		panic("find 2")
	}
	if ce, ok := err.(codeError); !ok || ce.code != 42 {
		panic("assert to a struct")
	}
	_, err = find(3)
	if !errors.Is(err, errNotFound) || err == errNotFound {
		panic("wrapping")
	}
	if err.Error() != "find 3: not found" {
		panic("message: " + err.Error())
	}
	if errors.Is(err, errors.New("not found")) {
		panic("errors compare by identity")
	}
	if describe(nil) != "nil" || describe(7) != "int 7" || describe("x") != "string x" || describe(square{1}) != "shape" || describe(true) != "other" {
		panic("type switch")
	}
	var s shape
	if s != nil {
		panic("zero interface")
	}
}
