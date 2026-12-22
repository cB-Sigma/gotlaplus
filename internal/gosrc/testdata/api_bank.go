// want: invariant: NeverNegative is false
// callers: 2
// Package bank lets callers withdraw from one balance. Withdraw checks the
// balance and subtracts under the lock, but in two separate critical
// sections, so two callers can both pass the check.
package bank

import "sync"

var (
	mu      sync.Mutex
	balance = 2
)

func Withdraw(n int) {
	mu.Lock()
	enough := balance >= n
	mu.Unlock()
	if enough {
		mu.Lock()
		balance = balance - n
		mu.Unlock()
	}
}

func NeverNegative() bool { return balance >= 0 }
