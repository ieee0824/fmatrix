package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMergeMax(t *testing.T) {
	rng := rand.New(rand.NewPCG(1089, 321))
	for n := 0; n < 300; n++ {
		a := make([]int, n)
		for mode := range 4 {
			for i := range a {
				switch mode {
				case 0:
					a[i] = i - 1000
				case 1:
					a[i] = -i
				case 2:
					a[i] = rng.IntN(7) - 3
				default:
					a[i] = int(rng.Uint64())
				}
			}
			q := newMergeMax(a)
			for i := range a {
				v := a[i]
				for j := i; j < n; j++ {
					v = max(v, a[j])
					if got := q.get(i, j+1); got != v {
						t.Fatal(n, mode, i, j, v, got)
					}
				}
			}
		}
	}
	a := make([]int, 65537)
	for i := range a {
		a[i] = int(rng.Uint64())
	}
	q := newMergeMax(a)
	for range 3000 {
		j := 1 + rng.IntN(len(a))
		i := rng.IntN(j)
		if q.get(i, j) != slices.Max(a[i:j]) {
			t.Fatal(i, j)
		}
	}
	count := 0
	for _, v := range q.top {
		count += len(v)
	}
	if count > len(a)+q.block {
		t.Fatal(count, q.block)
	}
}
