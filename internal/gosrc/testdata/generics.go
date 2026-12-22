// want: ok
package main

import "sync"

type number interface{ ~int | ~int64 }

func sum[T number](xs []T) T {
	var total T
	for _, x := range xs {
		total += x
	}
	return total
}

func mapOf[T, U any](xs []T, f func(T) U) []U {
	out := make([]U, 0)
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func first[K comparable, V any](m map[K]V, k K, fallback V) V {
	if v, ok := m[k]; ok {
		return v
	}
	return fallback
}

type stack[T any] struct {
	mu    sync.Mutex
	items []T
}

func (s *stack[T]) push(v T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = append(s.items, v)
}

func (s *stack[T]) pop() (T, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero T
	if len(s.items) == 0 {
		return zero, false
	}
	v := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	return v, true
}

func (s *stack[T]) size() int { return len(s.items) }

type pair[A, B any] struct {
	left  A
	right B
}

func swap[A, B any](p pair[A, B]) pair[B, A] { return pair[B, A]{p.right, p.left} }

type named interface{ name() string }

type dog struct{}

func (dog) name() string { return "dog" }

func names[T named](xs []T) string {
	out := ""
	for _, x := range xs {
		out += x.name()
	}
	return out
}

func main() {
	if sum([]int{1, 2, 3}) != 6 || sum([]int64{4}) != 4 {
		panic("sum")
	}
	strs := mapOf([]int{1, 2}, func(n int) string {
		if n == 1 {
			return "one"
		}
		return "many"
	})
	if len(strs) != 2 || strs[0] != "one" || strs[1] != "many" {
		panic("mapOf")
	}
	if first(map[string]int{"a": 1}, "a", 9) != 1 || first(map[string]int{}, "a", 9) != 9 {
		panic("first")
	}
	var s stack[string]
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.push("x")
		}()
	}
	wg.Wait()
	if v, ok := s.pop(); !ok || v != "x" || s.size() != 1 {
		panic("stack of strings")
	}
	ints := &stack[int]{}
	ints.push(7)
	if v, _ := ints.pop(); v != 7 {
		panic("stack of ints")
	}
	if _, ok := ints.pop(); ok {
		panic("empty stack")
	}
	p := swap(pair[int, string]{1, "a"})
	if p.left != "a" || p.right != 1 {
		panic("swap")
	}
	if names([]dog{{}, {}}) != "dogdog" {
		panic("a method of a type parameter")
	}
}
