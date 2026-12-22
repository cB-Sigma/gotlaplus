// want: ok
package main

import "sync"

type base struct {
	id   int
	tags []string
}

func (b *base) setID(id int) { b.id = id }
func (b base) label() string { return "base" }

type named interface{ label() string }

type logger interface{ log(msg string) }

type memLog struct{ lines []string }

func (m *memLog) log(msg string) { m.lines = append(m.lines, msg) }

type service struct {
	base
	*memLog
	sync.Mutex
	count int
}

type wrapper struct {
	logger
	prefix string
}

type point struct{ x, y int }

func origin() point { return point{} }

func main() {
	mem := &memLog{}
	s := &service{memLog: mem}
	s.setID(7)
	s.tags = append(s.tags, "a")
	if s.id != 7 || s.base.id != 7 || len(s.tags) != 1 || s.label() != "base" {
		panic("promoted fields and methods")
	}
	s.Lock()
	s.count++
	s.Unlock()
	s.log("hello")
	w := wrapper{logger: mem, prefix: ">"}
	w.log("again")
	if len(mem.lines) != 2 || len(s.lines) != 2 {
		panic("methods of an embedded pointer and an embedded interface")
	}
	var n named = s
	if n.label() != "base" {
		panic("an embedded method satisfies an interface")
	}
	if origin().x != 0 {
		panic("field of a temporary")
	}
	seen := map[point]bool{{1, 2}: true}
	seen[point{3, 4}] = true
	if !seen[point{1, 2}] || seen[point{0, 0}] || len(seen) != 2 {
		panic("struct keys")
	}
	grid := map[[2]int]string{{0, 1}: "x"}
	if grid[[2]int{0, 1}] != "x" {
		panic("array keys")
	}
}
