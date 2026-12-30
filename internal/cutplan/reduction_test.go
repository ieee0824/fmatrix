package cutplan

import (
	"math/rand/v2"
	"testing"
)

func isPartial(m matrix) bool {
	used := make([]bool, m.cols)
	for i := range m.rows {
		seen := false
		for j := range m.cols {
			v := m.at(i, j)
			if v.Sign() == 0 {
				continue
			}
			if !v.IsInt64() || v.Int64() != 1 || seen || used[j] {
				return false
			}
			seen, used[j] = true, true
		}
	}
	return true
}

func checkShrink(t *testing.T, d, x, e matrix) reduction {
	t.Helper()
	z := shrink(d, x, e)
	s, u := z.liveOut(), z.liveIn()
	a, b := checkRows(t, x), checkRows(t, e)
	if a != z.inRank || b != z.outRank || max(s, u) > a+b {
		t.Fatalf("live %d,%d vs %d+%d", s, u, a, b)
	}
	if !z.expand(z.core(d)).equal(d) || !isPartial(z.M) {
		t.Fatal("internal", d.rows, d.cols)
	}
	if !z.P.left(s).mul(z.F).mul(x).equal(x) || !e.mul(z.V).mul(z.R.top(u)).equal(e) {
		t.Fatal("exterior")
	}
	return z
}
func TestLocal(t *testing.T) {
	cases := 0
	for h := range 3 {
		for w := range 3 {
			for id := range 1 << (h*w + h + w) {
				a := enumerated(h+1, w+1, id, 2)
				checkShrink(t, a.sub(0, h, 0, w), a.sub(0, h, w, w+1), a.sub(h, h+1, 0, w))
				cases++
			}
		}
	}
	rng := rand.New(rand.NewPCG(182, 8))
	singular, partial := 0, 0
	for h := range 7 {
		for w := range 7 {
			for b := range 6 {
				for a := range 6 {
					d := sample(rng, h, w)
					if a == b {
						d = zeros(h, w)
					}
					z := checkShrink(t, d, sample(rng, h, a), sample(rng, b, w))
					if checkRows(t, z.P) < h || checkRows(t, z.R) < w {
						singular++
					}
					if z.M.rows != z.M.cols {
						partial++
					}
					cases++
				}
			}
		}
	}
	if singular == 0 || partial == 0 {
		t.Fatal("missing witnesses")
	}
	t.Log("cases", cases, "singular maps", singular, "unpaired", partial)
}
