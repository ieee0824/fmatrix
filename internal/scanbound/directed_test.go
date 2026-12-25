package scanbound

import (
	"math"
	"math/rand/v2"
	"testing"
)

func directSpan(rows []Directed, s Span, extra int) int64 {
	c := int64(rows[s.Root].Start)
	if s.Lo < s.Root && s.Root < s.Hi {
		if extra < 0 {
			return 1 << 58
		}
		c += int64(extra)
	}
	for i := s.Root; i > s.Lo; i-- {
		c += int64(rows[i].Backward)
	}
	for i := s.Root + 1; i <= s.Hi; i++ {
		c += int64(rows[i].Forward)
	}
	return c
}

// Enumerate cuts and starts. Do not use either prefix recurrence.
func allDirected(rows []Directed, extra int) []int64 {
	v := make([]int64, len(rows)+1)
	for i := range v {
		v[i] = math.MaxInt64
	}
	var walk func(int, int, int64)
	walk = func(l, k int, c int64) {
		if l == len(rows) {
			v[k] = min(v[k], c)
			return
		}
		for r := l; r < len(rows); r++ {
			for u := l; u <= r; u++ {
				if extra < 0 && l < u && u < r {
					continue
				}
				walk(r+1, k+1, c+directSpan(rows, Span{l, u, r}, extra))
			}
		}
	}
	walk(0, 0, 0)
	return v
}

func checkDirected(t *testing.T, rows []Directed) {
	t.Helper()
	b := DirectedBudgets(rows, max(1, len(rows)))
	for _, extra := range []int{Endpoints, 0, 3} {
		p := SolveDirected(rows, extra)
		all := allDirected(rows, extra)
		expect := all[0]
		for i, x := range b {
			expect = min(expect, all[i+1])
			if extra == Endpoints && (all[i+1] != x.ExactEnd || expect != x.End) ||
				extra == 0 && (all[i+1] != x.ExactFree || expect != x.Free) {
				t.Fatalf("k=%d extra=%d: %v costs %v got %v", i+1, extra, rows, all, x)
			}
		}
		last, c := 0, int64(0)
		for _, s := range p.Spans {
			if last != s.Lo || s.Root < s.Lo || s.Root > s.Hi {
				t.Fatal(s)
			}
			c += directSpan(rows, s, extra)
			last = s.Hi + 1
		}
		if p.Cost != expect || c != expect || last != len(rows) {
			t.Fatalf("extra=%d on %v got %+v want %v", extra, rows, p, expect)
		}
	}
}

func TestDirected(t *testing.T) {
	checkDirected(t, nil)
	for v := uint32(0); v < 1<<14; v++ {
		checkDirected(t, []Directed{{v & 3, 0, 0}, {v >> 2 & 3, v >> 4 & 3, v >> 6 & 3}, {v >> 8 & 3, v >> 10 & 3, v >> 12 & 3}})
	}
	r := rand.New(rand.NewPCG(816, 81))
	for n := 1; n <= 8; n++ {
		for i := 0; i < 100; i++ {
			x := make([]Directed, n)
			for j := range x {
				x[j] = Directed{r.Uint32(), r.Uint32(), r.Uint32()}
			}
			x[0].Forward, x[0].Backward = 0, 0
			checkDirected(t, x)
		}
	}
}

// The extremal triples for the two branches of the asymmetric bound.
func TestDirectedBudgetSharp(t *testing.T) {
	for p := int64(1); p <= 4; p++ {
		for q := int64(1); q <= 4; q++ {
			for k := 1; k <= 12; k++ {
				for _, limited := range []bool{false, true} {
					start, leaf, out, back := uint32(p), uint32(q+p*q), uint32(q), uint32(p)
					if limited {
						start, leaf, out, back = 0, 1, 1, uint32(p)
					}
					var x []Directed
					for i := 0; i < k; i++ {
						wall := uint32(0)
						if i > 0 {
							wall = 100000
						}
						x = append(x, Directed{leaf, wall, wall}, Directed{start, back, out}, Directed{leaf, out, back})
					}
					b := DirectedBudgets(x, 2*k)
					for j := 0; j <= k; j++ {
						free, end := b[k-1].Free, b[k+j-1].End
						delta := end - free
						den, num := int64(2*k), p*int64(k-j)
						if !limited {
							den, num = p+2*q, p*q
						}
						if delta*den != num*free {
							t.Fatalf("p=%d q=%d K=%d b=%d limited=%t got %d/%d", p, q, k, j, limited, end, free)
						}
					}
				}
			}
		}
	}
}
