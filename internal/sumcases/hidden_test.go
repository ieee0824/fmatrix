package sumcases

import (
	"slices"
	"testing"
)

func TestHiddenRandom(t *testing.T) {
	for _, b := range []int{6, 8, 12, 18, 24} {
		n := b * b
		a := HiddenRandom(b, 1, 20261230)
		orig := slices.Clone(a)
		RotateParity(a, n)
		if slices.Equal(a, orig) {
			t.Fatal("no change")
		}
		for i, x := range a {
			if x < 2 || x > 2000000000000 || x&1 != orig[i]&1 {
				t.Fatal(i, x)
			}
		}
		for i := range n {
			x, y := a[i*n:][:n], orig[i*n:][:n]
			slices.Sort(x)
			slices.Sort(y)
			if !slices.Equal(x, y) {
				t.Fatal("changed row", i)
			}
		}
	}
}
