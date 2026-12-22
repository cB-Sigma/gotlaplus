// want: ok
package main

import "sort"

func fill(xs []int, v int) {
	for i := range xs {
		xs[i] = v
	}
}

type byLen []string

func (b byLen) Len() int           { return len(b) }
func (b byLen) Less(i, j int) bool { return len(b[i]) < len(b[j]) }
func (b byLen) Swap(i, j int)      { b[i], b[j] = b[j], b[i] }

func sum(xs ...int) int {
	total := 0
	for _, x := range xs {
		total += x
	}
	return total
}

func main() {
	a := []int{1, 2, 3, 4}
	b := a[1:3]
	b[0] = 20
	if a[1] != 20 || len(b) != 2 || cap(b) != 3 {
		panic("a slice of a slice shares its elements")
	}
	fill(a[2:], 9)
	if a[2] != 9 || a[3] != 9 || b[1] != 9 {
		panic("a function writes through its slice parameter")
	}
	c := append(b, 7) // there is room: this overwrites a[3]
	if a[3] != 7 || len(c) != 3 {
		panic("append with room writes into the shared array")
	}
	d := append(a, 5) // no room: a new array
	d[0] = 100
	if a[0] != 1 || len(d) != 5 || cap(d) < 5 {
		panic("append without room copies")
	}
	var arr [3]int
	view := arr[:]
	view[1] = 5
	if arr[1] != 5 || len(arr[1:]) != 2 {
		panic("a slice of an array points into it")
	}
	words := byLen{"ccc", "a", "bb"}
	sort.Sort(words)
	if words[0] != "a" || words[2] != "ccc" || !sort.IsSorted(words) {
		panic("sort.Sort through the methods")
	}
	dst := make([]int, 2, 5)
	if n := copy(dst, a); n != 2 || dst[0] != 1 || dst[1] != 20 || cap(dst) != 5 {
		panic("copy")
	}
	bs := []byte("hi")
	bs[0] = 'H'
	if string(bs) != "Hi" || sum(a...) != 37 || sum() != 0 {
		panic("bytes and variadics")
	}
	var none []int
	if none != nil || len(none) != 0 || append(none, 1)[0] != 1 {
		panic("nil slice")
	}
	grid := [][]int{{1}, {2, 3}}
	row := grid[1]
	row[0] = 8
	if grid[1][0] != 8 {
		panic("slices of slices")
	}
}
