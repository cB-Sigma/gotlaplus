// want: ok
package main

import "sync"

type counter struct{ n int }

func (c *counter) inc() { c.n++ }

func apply(xs []int, f func(int) int) []int {
	var out []int
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func double(x int) int { return 2 * x }

func adder(n int) func(int) int {
	return func(x int) int { return x + n }
}

func sum(xs ...int) int {
	total := 0
	for _, x := range xs {
		total += x
	}
	return total
}

func main() {
	ys := apply([]int{1, 2}, double)
	zs := apply(ys, adder(10))
	if sum(zs...) != 26 || sum() != 0 || sum(1, 2, 3) != 6 {
		panic("higher-order functions")
	}
	total := 0
	add := func(x int) { total += x }
	add(1)
	add(2)
	if total != 3 {
		panic("a closure shares its variables")
	}
	c := &counter{}
	inc := c.inc
	inc()
	inc()
	if c.n != 2 {
		panic("method value")
	}
	var later []func()
	for i := 0; i < 3; i++ {
		later = append(later, func() { total += i })
	}
	for _, f := range later {
		f()
	}
	if total != 6 {
		panic("each iteration has its own i")
	}
	var once sync.Once
	setup := func() { total = 100 }
	once.Do(setup)
	once.Do(setup)
	var wg sync.WaitGroup
	wg.Add(1)
	done := func() { wg.Done() }
	go done()
	wg.Wait()
	defer add(1)
	var none func()
	if none != nil || total != 100 {
		panic("nil func")
	}
}
