// want: ok
package main

func classify(n int) string {
	switch {
	case n < 0:
		return "negative"
	case n == 0:
		return "zero"
	}
	switch n % 2 {
	case 0:
		return "even"
	default:
		return "odd"
	}
}

func main() {
	if classify(-1) != "negative" || classify(0) != "zero" || classify(4) != "even" || classify(3) != "odd" {
		panic("classify")
	}
	count := 0
outer:
	for i := 0; i < 3; i++ {
		for j := range 3 {
			if j == 2 {
				continue outer
			}
			if i == 2 {
				break outer
			}
			count++
		}
	}
	if count != 4 {
		panic("loops")
	}
	total := 0
	for _, v := range []int{1, 2, 3} {
		if v == 2 && total > 0 || v == 3 {
			total += v
		}
	}
	if total != 3 {
		panic("range")
	}
}
