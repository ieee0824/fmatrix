package productgrid

import (
	"math"
	"testing"
)

// The lower bound is over characteristic zero. These four additions
// in Z/(2^64) work because q*q == 1 modulo 2^64. This q is positive
// and representable by int64, even though the same identity fails in Z.
func TestPureWordException(t *testing.T) {
	q := int64(math.MaxInt64)
	for _, x := range [][3]int64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {6, -5, -9}, {math.MinInt64, math.MaxInt64, 4}} {
		u := q*x[0] + x[1] + x[2]
		got := [3]int64{u, q*u + (1-q)*x[2], q*u + (1-q)*x[1]}
		for j := range 3 {
			want := q*x[j] + x[(j+1)%3] + x[(j+2)%3]
			if got[j] != want {
				t.Fatal(x, j, want, got)
			}
		}
	}
}

// Multiplicative character used to prove the pure-gate bound. Only
// the restricted rational examples below are evaluated here. In each
// pair p/d > 1 is not a perfect power in Q, and q=(p/d)^degree with
// degree 1 or 2. Clear the common denominator of the four
// arguments for the sets A,H,C,D. Remove powers of p/d
// from each positive integer y. Distinct residues belong to different
// monomials. Within a residue, chi(p/d)^degree = -1/(b-1).
type characterTerms struct {
	keys   [4]int
	scales [4]int
}

func classTerms(y [4]int, p, d, degree, b int) characterTerms {
	var m characterTerms
	var powers [4]int
	maxpow := 0
	for i, v := range y {
		if v == 0 {
			continue
		}
		e := 0
		for v%p == 0 {
			v = v / p * d
			e++
		}
		m.keys[i] = 2*v + e%degree
		powers[i] = e / degree
		maxpow = max(maxpow, powers[i])
	}
	for i, e := range powers {
		c := 1
		for range maxpow - e {
			c *= 1 - b
		}
		m.scales[i] = c
	}
	return m
}
func (m characterTerms) vanishes(w [4]int) bool {
	for i, k := range m.keys {
		if w[i] == 0 {
			continue
		}
		s := 0
		for j, v := range w {
			if k == m.keys[j] {
				s += v * m.scales[j]
			}
		}
		if s != 0 {
			return false
		}
	}
	return true
}
func checkTarget(t *testing.T, limit, width int) (int, int) {
	n, exceptions := 0, 0
	for _, qd := range [][2]int{{2, 1}, {3, 1}, {5, 1}, {6, 1}, {7, 1}, {10, 1}, {11, 1}, {12, 1}, {15, 1}, {3, 2}, {4, 3}, {5, 4}, {9, 8}} {
		for _, degree := range []int{1, 2} {
			for b := 3; b <= width; b++ {
				bad := 0
				for u := 1; u <= limit; u++ {
					for v := 1; v <= limit; v++ {
						s, r := u, v
						for r != 0 {
							s, r = r, s%r
						}
						if s != 1 {
							continue
						}
						y := [4]int{u, v, u + v, max(u, v) - min(u, v)}
						z := classTerms(y, qd[0], qd[1], degree, b)
						for a := 0; a <= b; a++ {
							for h := 0; h+a <= b; h++ {
								for c := 0; c+a+h <= b; c++ {
									d := b - a - h - c
									if c+d == 0 || d > 0 && u == v {
										continue
									}
									size := [4]int{a, h, c, d}
									mn, mx := math.MaxInt, 0
									for j, g := range size {
										if g != 0 {
											mn = min(mn, y[j])
											mx = max(mx, y[j])
										}
									}
									if mn == mx {
										continue
									}
									for j, g := range size {
										if g == 0 {
											continue
										}
										w := size
										w[j] -= b
										n++
										if !z.vanishes(w) {
											continue
										}
										// In this case one parent has the absolute values
										// of a different target, with mixed signs.
										if !(degree == 1 && qd == [2]int{2, 1} && j == 2 && c == 1 && d == b-2 &&
											(u == 3 && v == 1 && a == 0 && h == 1 || u == 1 && v == 3 && a == 1 && h == 0)) {
											t.Fatal(qd, degree, b, y, size, j, w)
										}
										bad++
									}
								}
							}
						}
					}
				}
				want := 0
				if qd == [2]int{2, 1} && degree == 1 && limit >= 3 {
					want = 2
				}
				if bad != want {
					t.Fatal(qd, degree, b, bad, want)
				}
				exceptions += bad
			}
		}
	}
	return n, exceptions
}
func TestTargetCancellation(t *testing.T) {
	// The largest common integer power needed is at most 9^5.
	size, width := 20, 10
	if testing.Short() {
		size, width = 6, 5
	}
	n, ex := checkTarget(t, size, width)
	t.Log("target partitions", n, "requiring enlarged parent", ex)
}
