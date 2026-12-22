// want: ok
package main

type entry struct{ hits int }

func main() {
	m := map[string]int{"a": 1}
	m["b"] = 2
	m["a"]++
	if m["a"] != 2 || m["b"] != 2 || m["missing"] != 0 || len(m) != 2 {
		panic("reads and writes")
	}
	if _, ok := m["missing"]; ok {
		panic("a missing key is present")
	}
	v, ok := m["b"]
	if !ok || v != 2 {
		panic("comma ok")
	}
	delete(m, "a")
	delete(m, "never there")
	if len(m) != 1 {
		panic("delete")
	}
	other := m // the same map, not a copy
	other["c"] = 3
	if m["c"] != 3 {
		panic("maps are references")
	}
	var none map[int]bool
	if none[1] || len(none) != 0 || none != nil {
		panic("a nil map reads as empty")
	}
	byID := make(map[int]entry)
	byID[7] = entry{hits: 1}
	if byID[7].hits != 1 || byID[8].hits != 0 {
		panic("struct values")
	}
	sum := 0
	for k, n := range map[int]int{1: 10, 2: 20} {
		sum += k + n
	}
	if sum != 33 {
		panic("range")
	}
}
