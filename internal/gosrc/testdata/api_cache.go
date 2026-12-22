// want: invariant: SizeMatches is false
// Package cache keeps a map and a separate count of its entries. Remove
// decrements the count even when the key was not there.
package cache

var (
	items = map[int]bool{}
	size  int
)

func Add(k int) {
	if !items[k] {
		items[k] = true
		size++
	}
}

func Remove(k int) {
	delete(items, k)
	size--
}

func SizeMatches() bool { return size == len(items) }
