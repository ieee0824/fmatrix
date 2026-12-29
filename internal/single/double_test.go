package single

import (
	"slices"
	"testing"
)

func TestDoubleSequence(t *testing.T) {
	if DoubleSequence == nil {
		t.Skip("no host double-precision BLAS")
	}
	defer Start()()
	a := []float64{1, 3, 7, -1, 6, 10}
	b := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	for _, n := range []int{1, 2} {
		out := make([]float64, 2*n)
		f := DoubleSequence(out, a, b, 2, 3, n, 2)
		f(3)
		want := make([]float64, len(out))
		for i := range 2 {
			for j := range 3 {
				for h := range n {
					want[i*n+h] += a[3*i+j] * b[(3+j)*n+h]
				}
			}
		}
		if !slices.Equal(out, want) {
			t.Fatal(n, out, want)
		}
	}
}
