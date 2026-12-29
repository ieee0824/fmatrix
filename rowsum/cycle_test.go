package rowsum

import (
	"fmatrix/internal/sumcases"
	"testing"
)

func TestPriceCycle(t *testing.T) {
	for _, shape := range [][3]int{{3, 2, 1}, {4, 2, 2}, {6, 2, 2}, {4, 3, 2}, {17, 5, 1}} {
		n, s, l := shape[0], shape[1], shape[2]
		g := sumcases.Cycle(n, s, l)
		m := n * (s + 1 + l*(s+2))
		if g.Rows() != m || g.K != (s+1+l)*n || len(g.Columns) != n*(2*(s+1)+(s+2)*l*(l+5)/2) {
			t.Fatal("shape", shape, g)
		}
		for _, p := range []Prices{{1, 0}, {5, 1}, {5, 2}, {1, 1}} {
			a, b := int(p.Add), int(p.Shared)
			want := uint64(m*a + n*min((s+1)*b, a+b) + (l-1)*n*min((s+2)*b, a+b))
			for i, u := range []sumcases.Matrix{g, g.Transpose()} {
				opt := PricedOptions{Prices: p, Budget: 1 << 25}
				r := checkPriced(t, u.Dense(), u.Rows(), u.K, opt)
				f := int(want) + (m-u.Rows())*a
				if !r.TiesCertified || r.Cost != uint64(f) || r.ExactDP == 0 {
					t.Fatal(shape, i, p, r, f)
				}
				if i == 0 && n == 4 && s == 2 {
					t.Log("cycle", shape, p, r.Additions, r.Shared, r.Frontier, r.PeakStates, r.Work)
				}
			}
		}
	}
}

func TestStarOrders(t *testing.T) {
	for _, n := range []int{3, 4, 7, 100, 600} {
		for _, first := range []bool{false, true} {
			g := sumcases.Star(n, first)
			p := PricedOptions{Prices: Prices{1, 1}, Budget: 1 << 18}
			a := g.Dense()
			r := checkPriced(t, a, g.Rows(), g.K, p)
			want := uint64(2*n + 2)
			if r.Bound > want || r.Cost < want || !first && (!r.TiesCertified || r.Cost != want || r.Shared != 1) {
				t.Fatal(n, first, r)
			}
			t.Log("pairs first", first, n, r.Cost, r.Bound, r.Work, r.Frontier, r.PeakStates)
		}
	}
}
