// want: invariant
// Package bank moves money between two accounts. Withdraw checks the
// balance and then subtracts, and with two callers both checks can pass.
package bank

var balance = 2

func Withdraw(n int) {
	if balance >= n {
		balance = balance - n
	}
}

func NeverNegative() bool { return balance >= 0 }
