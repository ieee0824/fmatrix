package intproduct

import (
	"math"
	"slices"
	"testing"
)

func TestGapRows(t *testing.T) {
	for _, k := range []int{1, 3600, math.MaxInt32} {
		x := []int32{int32(k), 0, int32(k) / 2, 0, int32(k) - 1}
		for _, n := range []int{1, 3, 5} {
			a := make([]int64, len(x)*n)
			b := slices.Clone(a)
			Gaps(a, x, x[:n], k)
			for i := range b {
				b[i] = -1
			}
			GapRows(b, x, x[:n], k)
			if !slices.Equal(a, b) {
				t.Fatal(k, n, a, b)
			}
		}
	}
}
