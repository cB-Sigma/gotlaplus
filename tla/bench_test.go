package tla_test

import (
	"testing"

	"github.com/cB-Sigma/gotlaplus/tla"
)

func BenchmarkLockedCounter3(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if res := tla.Run(counter(3, true)); !res.OK() {
			b.Fatal(res)
		}
	}
}
