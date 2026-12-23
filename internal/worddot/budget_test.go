package worddot

import (
	"slices"
	"testing"
)

func TestBudgetEndpoints(t *testing.T) {
	// For each right vector and each possible pair of sign caps,
	// enumerate all admissible left rows, including the zero row.
	tested := 0
	for k, variants := 1, 5; k <= 4; k, variants = k+1, variants*5 {
		x := make([]int8, k)
		for id := range variants {
			v := id
			for i := range x {
				x[i] = int8(v%5 - 2)
				v /= 5
			}
			mid := centeredEdge(x, 1, 0, 0, k, 0, -1, 1, Median, 2, allowance{}).center
			var high, low [5][9]int32
			for code := range 1 << (2 * k) {
				rem, pos, neg := code, 0, 0
				var result int32
				for _, r := range x {
					h := rem&3 - 2
					rem >>= 2
					pos += max(h, 0)
					neg += max(-h, 0)
					result += int32(h) * (int32(r) - mid)
				}
				for p := pos; p <= k; p++ {
					for n := neg; n <= 2*k; n++ {
						high[p][n] = max(high[p][n], result)
						low[p][n] = min(low[p][n], result)
					}
				}
			}
			for p := 0; p <= k; p++ {
				for n := 0; n <= 2*k; n++ {
					s := centeredEdge(x, 1, 0, 0, k, 0, -1, 1, Budget, 2, allowance{budget: budget{uint16(p), uint16(n)}})
					if s.center != mid || int32(s.pos) != high[p][n] || -int32(s.neg) != low[p][n] {
						t.Fatal(k, x, p, n, s, low[p][n], high[p][n])
					}
					tested++
				}
			}
		}
	}
	t.Log("exact endpoint pairs", tested)
}

func rotations() []int8 {
	col := [...]int8{0, -1, -4, 4, -4, 1, 3, 2}
	var x []int8
	for i := range col {
		for j := range 4 {
			x = append(x, col[(i+j)%len(col)])
		}
	}
	return x
}

func TestFourColumnBoundary(t *testing.T) {
	// All three multisets have the same sum (-4), the midpoint.
	x := rotations()
	for i, a := range [][]int8{
		{7, 7, 4, 0, 0, -6, -8, -8},
		{7, 7, 5, 0, 0, -7, -8, -8},
		{7, 6, 5, 1, -1, -6, -8, -8},
	} {
		p, err := PackBudget(a, 1, 8, 4, 8)
		if err != nil || p.Bytes() != 10 || p.sums[0] != -4 {
			t.Fatal(err, p)
		}
		caps := p.limits[0]
		if (i == 0 && caps != (budget{18, 22})) || (i != 0 && caps != (budget{19, 23})) {
			t.Fatal(caps)
		}
		for _, mode := range []Mode{Median, Budget} {
			tr, _, fits := choose(x, 4, 0, 4, 4, 0, 8, mode, false, allowance{budget: caps})
			hit := i == 0 && mode == Budget
			if fits != hit || (hit && tr.width != 32) || (!hit && tr.width != 36) {
				t.Fatal(i, mode, tr.width)
			}
			if hit {
				for _, e := range tr.order {
					if e.low != -128 || e.mask != 255 {
						t.Fatal(e)
					}
				}
			}
			dst := make([]int32, 4)
			c, err := p.MulTree(dst, x, 4, 4, mode, false, make([]uint32, p.WorkLen(8)))
			if err != nil || (c.Together == 1) != hit || !slices.Equal(dst, dense(a, x, 1, 8, 4)) {
				t.Fatal(c, err, dst)
			}
		}
	}
}

func TestBudgetProducts(t *testing.T) {
	const m = 11
	for _, w := range []int{1, 2, 4} {
		for _, k := range []int{1, 7, 8, 9, 31, 32, 33, 128, 256, 389} {
			for _, n := range []int{3, 4, 7, 12} {
				a, x := sample(w, m, k, n)
				for kind := range 3 {
					if kind == 1 {
						for i := range a {
							if i%13 != 0 {
								a[i] = 0
							}
						}
					}
					if kind == 2 {
						clear(a)
					}
					p, err := PackBudget(a, m, k, w, PanelLen(w))
					if err != nil {
						t.Fatal(err)
					}
					work := make([]uint32, p.WorkLen(8))
					dst := make([]int32, m*n)
					s, err := p.MulTree(dst, x, n, 4, Budget, false, work)
					if err != nil || !slices.Equal(dst, dense(a, x, m, k, n)) {
						t.Fatal(w, m, k, n, kind, s, err)
					}
					if kind == 2 && s.Split != 0 {
						t.Fatal(s)
					}
				}
			}
		}
	}
	a, x := sample(4, 32, 32, 4)
	p, _ := PackCentered(a, 32, 32, 4, 32)
	if _, err := p.MulTree(make([]int32, 128), x, 4, 4, Budget, false, make([]uint32, p.WorkLen(8))); err != ErrLayout {
		t.Fatal(err)
	}
}
