// Package slices is gotlaplus's stand-in for the standard slices package.
//
// gotlaplus treats a slice as a value, so the functions that rearrange
// their argument are marked "in place": slices.Sort(x) is translated as
// x = inplaceSort(x).
package slices

import "cmp"

func Sort[S ~[]E, E cmp.Ordered](x S)                   { panic("gotlaplus: in place") }
func SortFunc[S ~[]E, E any](x S, cmp func(a, b E) int) { panic("gotlaplus: in place") }
func Reverse[S ~[]E, E any](x S)                        { panic("gotlaplus: in place") }

func inplaceSort[S ~[]E, E cmp.Ordered](x S) S {
	for i := 1; i < len(x); i++ {
		for j := i; j > 0 && x[j] < x[j-1]; j-- {
			x[j], x[j-1] = x[j-1], x[j]
		}
	}
	return x
}

func inplaceSortFunc[S ~[]E, E any](x S, cmp func(a, b E) int) S {
	for i := 1; i < len(x); i++ {
		for j := i; j > 0 && cmp(x[j], x[j-1]) < 0; j-- {
			x[j], x[j-1] = x[j-1], x[j]
		}
	}
	return x
}

func inplaceReverse[S ~[]E, E any](x S) S {
	for i, j := 0, len(x)-1; i < j; i, j = i+1, j-1 {
		x[i], x[j] = x[j], x[i]
	}
	return x
}

func Index[S ~[]E, E comparable](s S, v E) int {
	for i := 0; i < len(s); i++ {
		if s[i] == v {
			return i
		}
	}
	return -1
}

func Contains[S ~[]E, E comparable](s S, v E) bool { return Index(s, v) >= 0 }

func Equal[S ~[]E, E comparable](a, b S) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func Max[S ~[]E, E cmp.Ordered](x S) E {
	if len(x) == 0 {
		panic("slices.Max: empty list")
	}
	m := x[0]
	for i := 1; i < len(x); i++ {
		if x[i] > m {
			m = x[i]
		}
	}
	return m
}

func Min[S ~[]E, E cmp.Ordered](x S) E {
	if len(x) == 0 {
		panic("slices.Min: empty list")
	}
	m := x[0]
	for i := 1; i < len(x); i++ {
		if x[i] < m {
			m = x[i]
		}
	}
	return m
}

func IsSorted[S ~[]E, E cmp.Ordered](x S) bool {
	for i := 1; i < len(x); i++ {
		if x[i] < x[i-1] {
			return false
		}
	}
	return true
}
