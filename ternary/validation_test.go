package ternary

import "testing"

func TestPackValidatesEveryPanel(t *testing.T) {
	// A leading nonzero stops the all-zero shortcut. Invalid digits must
	// still be detected, including in a final partial row or inner tile.
	const m = 5
	for _, strategy := range []Strategy{Auto, Vector, VectorAdd, Fixed, Reuse, Pooled} {
		for _, k := range []int{1, 3, 7, 127, 128, 129, 131, 255, 256, 259} {
			a := make([]int8, m*k)
			for _, pos := range []int{0, k - 1, 2*k + min(127, k-1), m*k - 1} {
				for _, v := range []int8{-128, -2, 2, 127} {
					a[0], a[pos] = 1, v
					p, err := Pack(a, m, k, Options{Strategy: strategy, Rows: 2})
					if p != nil || err != ErrValue {
						t.Fatalf("strategy=%d k=%d index=%d value=%d p=%v err=%v", strategy, k, pos, v, p, err)
					}
					a[pos] = 0
				}
			}
		}
	}
}
