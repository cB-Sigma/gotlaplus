// Package sort is gotlaplus's stand-in for the standard sort package.
package sort

func Ints(x []int) {
	for i := 1; i < len(x); i++ {
		for j := i; j > 0 && x[j] < x[j-1]; j-- {
			x[j], x[j-1] = x[j-1], x[j]
		}
	}
}

func Strings(x []string) {
	for i := 1; i < len(x); i++ {
		for j := i; j > 0 && x[j] < x[j-1]; j-- {
			x[j], x[j-1] = x[j-1], x[j]
		}
	}
}

func IntsAreSorted(x []int) bool {
	for i := 1; i < len(x); i++ {
		if x[i] < x[i-1] {
			return false
		}
	}
	return true
}

func StringsAreSorted(x []string) bool {
	for i := 1; i < len(x); i++ {
		if x[i] < x[i-1] {
			return false
		}
	}
	return true
}

// SearchInts returns where x is, or would be inserted, in a sorted slice.
func SearchInts(a []int, x int) int {
	for i := 0; i < len(a); i++ {
		if a[i] >= x {
			return i
		}
	}
	return len(a)
}

// Interface is what Sort needs from a collection.
type Interface interface {
	Len() int
	Less(i, j int) bool
	Swap(i, j int)
}

// Sort sorts data with an insertion sort, which is stable.
func Sort(data Interface) {
	for i := 1; i < data.Len(); i++ {
		for j := i; j > 0 && data.Less(j, j-1); j-- {
			data.Swap(j, j-1)
		}
	}
}

func Stable(data Interface) { Sort(data) }

func IsSorted(data Interface) bool {
	for i := 1; i < data.Len(); i++ {
		if data.Less(i, i-1) {
			return false
		}
	}
	return true
}

// Slice and SliceStable work on a slice of any type. The real ones swap
// elements through reflection; here a call is translated to genericSlice
// with the type of the slice that is passed.
func Slice(x any, less func(i, j int) bool)       { panic("gotlaplus: generic") }
func SliceStable(x any, less func(i, j int) bool) { panic("gotlaplus: generic") }

func genericSlice[S ~[]E, E any](x S, less func(i, j int) bool) {
	for i := 1; i < len(x); i++ {
		for j := i; j > 0 && less(j, j-1); j-- {
			x[j], x[j-1] = x[j-1], x[j]
		}
	}
}

func genericSliceStable[S ~[]E, E any](x S, less func(i, j int) bool) {
	genericSlice(x, less)
}
