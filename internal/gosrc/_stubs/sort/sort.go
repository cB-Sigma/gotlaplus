// Package sort is gotlaplus's stand-in for the standard sort package.
//
// gotlaplus treats a slice as a value, so a function cannot sort its
// argument in place. Ints and Strings are marked "in place": a call
// sort.Ints(x) is translated as x = inplaceInts(x).
package sort

func Ints(x []int)       { panic("gotlaplus: in place") }
func Strings(x []string) { panic("gotlaplus: in place") }

func inplaceInts(x []int) []int {
	for i := 1; i < len(x); i++ {
		for j := i; j > 0 && x[j] < x[j-1]; j-- {
			x[j], x[j-1] = x[j-1], x[j]
		}
	}
	return x
}

func inplaceStrings(x []string) []string {
	for i := 1; i < len(x); i++ {
		for j := i; j > 0 && x[j] < x[j-1]; j-- {
			x[j], x[j-1] = x[j-1], x[j]
		}
	}
	return x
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

// Interface, Sort, Stable and Slice rearrange a slice through methods or
// reflection, which gotlaplus's slices cannot do. Use slices.SortFunc.
type Interface interface {
	Len() int
	Less(i, j int) bool
	Swap(i, j int)
}

func Sort(data Interface)                         { panic("gotlaplus: not supported") }
func Stable(data Interface)                       { panic("gotlaplus: not supported") }
func Slice(x any, less func(i, j int) bool)       { panic("gotlaplus: not supported") }
func SliceStable(x any, less func(i, j int) bool) { panic("gotlaplus: not supported") }
