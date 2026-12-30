package factorgrid

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Two irreducible axes (L,t) and (t,L), with t=2^d.
// E_i and F_z enumerate distinct indicator sets, in bit order.
// Tests only need t<=16 and L=t+1.
func capacityExample(d int) []int64 {
	h := 1 << d
	l := h + 1
	n := l * h
	a := make([]int64, n*n)
	for i := range l {
		for s := range h {
			row := a[(i*h+s)*n : (i*h+s+1)*n]
			lo := 4
			for w := range h {
				u := 0
				if i >= 1 && i <= d {
					u = 1 - (w >> (i - 1) & 1)
				} else if i > d && w > 0 {
					u = (i - d) >> (w - 1) & 1
				}
				for z := range l {
					b, v := 0, 0
					if z >= 1 && z <= d {
						b = w >> (z - 1) & 1
						if s != 0 {
							v = 1 - (s >> (z - 1) & 1)
						}
					} else if s != 0 {
						v = 1
						if z > d {
							v += (z - d) >> (s - 1) & 1
						}
					}
					q := b + u + v
					row[w*l+z] = 1 << q
					lo = min(lo, q)
				}
			}
			for j := range row {
				row[j] >>= lo
			}
		}
	}
	return a
}

func TestWidthGap(t *testing.T) {
	rng := rand.New(rand.NewPCG(204, 53))
	if _, err := CompileExtra([]int64{1}, 1, 1, StorageFirst, -1); err != ErrExtra {
		t.Fatal(err)
	}
	for d := 2; d <= 4; d++ {
		h := 1 << d
		l := h + 1
		n := l * h
		a := capacityExample(d)
		for _, extra := range []int{0, l - 1, l, math.MaxInt} {
			p, err := CompileExtra(a, n, n, StorageFirst, extra)
			if err != nil {
				t.Fatal(err)
			}
			s := p.Stats()
			coeff, indices, peak := 2*n*h, 0, n
			if extra >= l {
				coeff, indices, peak = 2*n*(d+1), 2*l, l*l
			}
			if s.Factors != 2 || s.Coefficients != coeff || s.IndexBytes != indices || p.WorkLen() != peak+h {
				t.Fatal(d, extra, p.WorkLen(), s, p.Steps())
			}
			checkApplication(t, a, n, n, rng, p)
			checkPaths(t, a, n, n, p)
			t.Log("order", n, "capacity extra", extra, "live", peak, "bytes", 8*coeff+indices, "ops", s.Additions+s.Multiplies)
		}
	}
}

func TestExtraOrders(t *testing.T) {
	rng := rand.New(rand.NewPCG(204, 59))
	count := 0
	for z := range 6 {
		g := [][]Axis{
			{{3, 2}, {2, 5}, {2, 3}, {5, 2}},
			{{2, 3}, {2, 3}, {7, 2}, {2, 3}},
			{{2, 5}, {2, 5}, {3, 2}, {3, 2}},
		}[z%3]
		a, m, n := planted(rng, g, z%3, z%2)
		l, err := Analyze(a, m, n)
		if err != nil {
			t.Fatal(err)
		}
		v, _ := source(a, m, n)
		_, d := strip(v, l)
		end := max(l.Height, l.Width)
		for _, extra := range []int{1, end / 2, 2 * end, m * n} {
			for _, goal := range []Objective{OperationsFirst, StorageFirst} {
				best, k := exhaustivePrice(t, d, l, goal, end+extra)
				p, err := CompileExtra(a, m, n, goal, extra)
				if err != nil {
					t.Fatal(err)
				}
				s := p.Stats()
				if p.live > end+extra || s.Additions+s.Multiplies-m-n-(n-p.w) != best.ops || uint64(s.Coefficients*8+s.IndexBytes) != best.bytes {
					t.Fatal("capacity", extra, p.live, l.Axes, goal, best, s, p.Steps())
				}
				checkApplication(t, a, m, n, rng, p)
				checkPaths(t, a, m, n, p)
				count += k
			}
		}
	}
	t.Log("feasible orders across budgets", count)
}
