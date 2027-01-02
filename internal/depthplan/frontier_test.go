package depthplan

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

// Verify actual disjoint A tiles, B lifetimes, output initialization
// and simultaneous storage. Does not use planning recurrences.
func checkVisits(t *testing.T, s Shape, v []Visit) {
	t.Helper()
	var covered int64
	done, loaded, lo, hi := s.Rows, 0, 0, 0
	for i, z := range v {
		if z.Rows < 1 || z.Depth < 1 || z.Begin < 0 || z.Begin > s.Rows-z.Rows ||
			z.Lo < 0 || z.Hi > s.Inner || z.At < z.Lo || z.At > z.Hi-z.Depth {
			t.Fatal(s, i, "shape", z)
		}
		for _, a := range v[:i] {
			if max(a.At, z.At) < min(a.At+a.Depth, z.At+z.Depth) &&
				max(a.Begin, z.Begin) < min(a.Begin+a.Rows, z.Begin+z.Rows) {
				t.Fatal(s, "repeat", a, z)
			}
		}
		if z.Add {
			if z.Begin < done {
				t.Fatal(s, "uninitialized", z)
			}
		} else {
			if z.Begin+z.Rows != done {
				t.Fatal(s, "initialize twice or out of order", done, z)
			}
			done = z.Begin
		}
		if z.Lo != loaded && (z.Lo != lo || min(z.Hi, loaded) > hi) {
			t.Fatal(s, "B reloaded or skipped", z, lo, hi, loaded)
		}
		loaded = max(loaded, z.Hi)
		lo, hi = z.Lo, z.Hi
		left := int64(z.Rows) * int64(z.Depth)
		if free := s.Words - int64(s.Cols)*(int64(s.Rows-done)+int64(hi-lo)); left > free {
			t.Fatal(s, "overflow", left-free, i, z)
		}
		covered += left
	}
	if covered != int64(s.Rows)*int64(s.Inner) || loaded != s.Inner || done != 0 {
		t.Fatal(s, "lost work", v)
	}
}

// Solve each of the two rectangle problems by trying every possible
// strip size on both axes. Try all prefix depths including those with
// a non-maximal suffix, and all heights where the phases can meet.
func bruteFrontier(s Shape) int {
	m, k, w := s.Rows, s.Inner, s.Cols
	f, inf := int(s.Words), m*k+1
	cost := func(e int, close bool) [][]int {
		v := make([][]int, m+1)
		for x := 0; x <= m; x++ {
			v[x] = make([]int, e+1)
			if x == 0 {
				continue
			}
			for y := 1; y <= e; y++ {
				best := inf
				for i := 0; i < x; i++ {
					live := x + y
					if close {
						live = m - i + e
					}
					if (x-i)*y+w*live <= f {
						best = min(best, 1+v[i][y])
					}
				}
				for j := 0; j < y; j++ {
					live := x + y
					if close {
						live = m + e - j
					}
					if x*(y-j)+w*live <= f {
						best = min(best, 1+v[x][j])
					}
				}
				v[x][y] = best
			}
		}
		return v
	}
	up := cost(k, false)
	best := inf
	for e := 0; e <= k; e++ {
		// This family can keep the first e right rows together
		// with all outputs at the turn, plus one word for A.
		if e > 0 && f <= (m+e)*w {
			continue
		}
		tail := 0
		if e < k {
			d := (f - m*w) / (m + w)
			if d < 1 {
				continue
			}
			tail = 1 + (k-e-1)/d
		}
		down := cost(e, true)
		for x := 0; x <= m; x++ {
			best = min(best, up[x][e]+down[m-x][e]+tail)
		}
	}
	if best == inf {
		return 0
	}
	return best
}

func TestFrontierAllCuts(t *testing.T) {
	n := 0
	for m := 1; m <= 9; m++ {
		for w := 1; w <= 4; w++ {
			for k := 1; k <= 7; k++ {
				for free := 0; free <= (m+w)*k; free++ {
					s := Shape{m, w, k, int64(m*w + free)}
					expected := bruteFrontier(s)
					a := s.Frontier(m*k + 1)
					if len(a) != expected || s.Frontier(expected-1) != nil {
						t.Fatal(s, expected, a)
					}
					if expected > 0 {
						checkVisits(t, s, a)
						if len(s.Frontier(expected)) != expected {
							t.Fatal("at exact budget", s, expected)
						}
					}
					n++
				}
			}
		}
	}
	t.Log("shape-budget comparisons", n)
}

func TestFrontierPaths(t *testing.T) {
	r := rand.New(rand.NewPCG(613010, 13))
	for range 300 {
		m, w, k := 2+r.IntN(210), 1+r.IntN(57), 1+r.IntN(200)
		s := Shape{m, w, k, int64(2*m*w + r.IntN(m*w+1))}
		v := s.Frontier(k + 1)
		if len(v) == 0 {
			if s.Words >= int64(m*w+m+w) {
				t.Fatal("no plan", s)
			}
			continue
		}
		checkVisits(t, s, v)
		if b := s.ExpansionBound(); b != nil && b.Wide.Cmp(big.NewRat(int64(len(v)), 1)) > 0 {
			t.Fatal(s, b.Wide, len(v))
		}
	}
	large := Shape{math.MaxInt32, math.MaxInt32, 1, math.MaxInt64}
	checkVisits(t, large, large.Frontier(1))
}

func TestFrontierExamples(t *testing.T) {
	for _, s := range []Shape{
		{1024, 128, 1024, 327680},
		{8192, 64, 3072, 1310720},
		{5120, 96, 1536, 1228800},
		{5120, 96, 1792, 1228800},
		{5120, 96, 1920, 1228800},
		{5120, 96, 2048, 1228800},
	} {
		whole := 1 + (s.Inner-1)/int((s.Words-int64(s.Rows*s.Cols))/int64(s.Rows+s.Cols))
		v := s.Frontier(whole)
		checkVisits(t, s, v)
		b := s.ExpansionBound()
		if b.Any.Cmp(big.NewRat(int64(len(v)-1), 1)) <= 0 || b.Wide.Cmp(big.NewRat(int64(len(v)), 1)) > 0 {
			t.Fatal(s, "certificate", b.Any, b.Wide, len(v))
		}
		if s.Frontier(len(v)-1) != nil {
			t.Fatal("smaller plan", s)
		}
		t.Log(s, b.Any.FloatString(6), len(v), whole)
		if s.Rows == 8192 && (len(v) != 30 || v[14].Hi != 1647 || v[15].Depth != 95) {
			t.Fatal("prefix and tail", v)
		}
	}
}
