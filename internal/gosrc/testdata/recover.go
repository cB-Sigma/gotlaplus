// want: ok
package main

import (
	"errors"
	"fmt"
	"sync"
)

var mu sync.Mutex

// safeDiv turns a division by zero into an error.
func safeDiv(a, b int) (q int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New("recovered")
		}
	}()
	q = a / b
	return q, nil
}

// locked releases the lock even when its body panics.
func locked(fail bool) (ok bool) {
	mu.Lock()
	defer mu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			ok = r == "boom"
		}
	}()
	if fail {
		explode()
	}
	return false
}

func explode() { panic("boom") }

// double shows a deferred function changing a named result with no panic.
func double(n int) (out int) {
	defer func() { out *= 2 }()
	return n + 1
}

func rethrow() (msg string) {
	defer func() {
		r := recover()
		msg = fmt.Sprintf("%v", r.(string))
	}()
	defer func() {
		if r := recover(); r != nil {
			panic("second")
		}
	}()
	panic("first")
}

func main() {
	if q, err := safeDiv(6, 3); q != 2 || err != nil {
		panic("no panic, no error")
	}
	if _, err := safeDiv(1, 0); err == nil || err.Error() != "recovered" {
		panic("the division by zero was not recovered")
	}
	if !locked(true) || locked(false) {
		panic("recover in a deferred call")
	}
	mu.Lock() // the lock was released both times
	mu.Unlock()
	if double(4) != 10 {
		panic("a deferred call changes a named result")
	}
	if rethrow() != "second" {
		panic("a panic in a deferred call replaces the first")
	}
	if recover() != nil {
		panic("recover outside a panic is nil")
	}
}
