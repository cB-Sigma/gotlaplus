// want: ok
package main

type point struct{ x, y int }

func (p point) sum() int { return p.x + p.y }

func (p *point) move(dx int) { p.x += dx }

func swap(a, b int) (int, int) { return b, a }

type grid struct {
	cells [2]point
	name  string
}

func main() {
	p := point{1, 2}
	p.move(3)
	if p.sum() != 6 {
		panic("move")
	}
	q := &p
	q.move(1)
	if p.x != 5 {
		panic("through a pointer")
	}
	a, b := swap(1, 2)
	a, b = b, a
	if a != 1 || b != 2 {
		panic("swap")
	}
	var g grid
	g.cells[1].y = 4
	g.name = "g" + "rid"
	c := g.cells[1]
	c.y++
	if g.cells[1].y != 4 || c.y != 5 || g.name != "grid" {
		panic("struct copy")
	}
	s := []int{1, 2, 3}
	t := append(s[1:], 9)
	if len(t) != 3 || t[2] != 9 || len(s[:1]) != 1 {
		panic("slices")
	}
}
