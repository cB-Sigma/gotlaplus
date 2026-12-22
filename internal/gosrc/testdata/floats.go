// want: ok
package main

type account struct{ balance float64 }

func average(xs []float64) float64 {
	total := 0.0
	for _, x := range xs {
		total += x
	}
	return total / float64(len(xs))
}

func main() {
	a := account{balance: 10.5}
	a.balance -= 0.25
	a.balance *= 2
	if a.balance != 20.5 || a.balance <= 20 || a.balance >= 21 {
		panic("arithmetic")
	}
	if average([]float64{1, 2, 4}) != 7.0/3 {
		panic("division")
	}
	if int(a.balance) != 20 || int(-a.balance) != -20 || float64(3)/2 != 1.5 {
		panic("conversions")
	}
	var rate float32 = 0.1
	rate++
	if rate != 1.1 || rate+0.2 != 1.3 {
		panic("decimal fractions are exact here")
	}
}
