package worddot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestFixedFour(t *testing.T) {
	r := rand.New(rand.NewPCG(658, 528))
	var hit, miss int
	for _, w := range []int{1, 2, 4} {
		for _, k := range []int{1, 7, 8, 9, 31, 32, 33, 128, 256, 257, 545} {
			for _, n := range []int{1, 2, 3, 4, 5, 8, 9, 17} {
				const m = 12
				a, x := sample(w, m, k, n)
				for kind := range 4 {
					if kind == 1 {
						for t := range k {
							for j := range n {
								x[t*n+j] = int8(r.IntN(3) - 1 + (j-3)*8)
							}
						}
					}
					if kind == 2 {
						for i := range a {
							if i%6 != 0 {
								a[i] = 0
							}
						}
					}
					if kind == 3 {
						for t := range k {
							for j := range n {
								if j%2 == 0 {
									x[t*n+j] = -128
								} else {
									x[t*n+j] = 127
								}
							}
						}
					}
					p, err := PackLevels(a, m, k, w, PanelLen(w))
					if err != nil {
						t.Fatal(err)
					}
					got := make([]int32, m*n+1)
					for i := range got {
						got[i] = -821
					}
					work := make([]uint32, p.WorkLen(8)+1)
					work[len(work)-1] = 450
					for _, mode := range []Mode{Direct, Median, Budget} {
						stats, err := p.MulFour(got[:m*n:m*n], x, n, mode, work[:len(work)-1:len(work)-1])
						if err != nil || !slices.Equal(got[:m*n], dense(a, x, m, k, n)) || got[m*n] != -821 || work[len(work)-1] != 450 {
							t.Fatal(m, k, n, w, mode, err, stats)
						}
						hit += stats.Together
						miss += stats.Split
					}
				}
			}
		}
	}
	if hit == 0 || miss == 0 {
		t.Fatal(hit, miss)
	}
}

func TestFixedFourAtBoundary(t *testing.T) {
	x := rotations()
	for i, a := range [][]int8{{7, 7, 4, 0, 0, -6, -8, -8}, {7, 7, 5, 0, 0, -7, -8, -8}} {
		p, err := PackBudget(a, 1, 8, 4, 8)
		if err != nil {
			t.Fatal(err)
		}
		dst := make([]int32, 4)
		work := make([]uint32, p.WorkLen(8))
		stats, err := p.MulFour(dst, x, 4, Budget, work)
		if err != nil || stats.Split != i || !slices.Equal(dst, dense(a, x, 1, 8, 4)) {
			t.Fatal(i, err, stats, dst)
		}
		if _, err := p.MulFour(dst, x, 4, Budget, work[1:]); err != ErrLayout {
			t.Fatal(err)
		}
		if testing.AllocsPerRun(10, func() {
			if _, err := p.MulFour(dst, x, 4, Budget, work); err != nil {
				panic("four")
			}
		}) != 0 {
			t.Fatal("heap")
		}
	}
}

func TestUncenteredFour(t *testing.T) {
	for _, w := range []int{1, 2, 4} {
		const m, n = 7, 9
		q := PanelLen(w)
		k := q + 7
		a, x := sample(w, m, k, n)
		for i := range x {
			x[i] = 0
		}
		// Exactly width 255 in the first group. One unit too much in
		// the second. The last short panel tests signed borrowing.
		take := 255 / ((1 << w) - 1)
		for t := range k {
			for j := range n {
				if t < take || (t == take && j == 7) || t >= q {
					x[t*n+j] = int8(2*((j+t)%2) - 1)
				}
			}
		}
		p, err := Pack(a, m, k, w)
		if err != nil {
			t.Fatal(err)
		}
		work := make([]uint32, p.WorkLen(8))
		got := make([]int32, m*n)
		stats, err := p.MulFour(got, x, n, Direct, work)
		if err != nil || stats.Together != 3 || stats.Split != 1 || !slices.Equal(got, dense(a, x, m, k, n)) {
			t.Fatal(w, err, stats)
		}
		for _, invalid := range []Mode{Anchor, Median, Budget} {
			if _, err := p.MulFour(got, x, n, invalid, work); err != ErrLayout {
				t.Fatal(invalid, err)
			}
		}
	}
}
