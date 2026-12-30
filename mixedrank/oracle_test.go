package mixedrank

import (
	"math"
	"testing"
)

// An independent row elimination, with inverses by extended Euclid.
// Input rows are mutable; this oracle never calls the planner's basis.
func rankOf(a [][]int) int {
	if len(a) == 0 {
		return 0
	}
	r := 0
	for col := range a[0] {
		at := r
		for at < len(a) && a[at][col] == 0 {
			at++
		}
		if at == len(a) {
			continue
		}
		a[at], a[r] = a[r], a[at]
		u, v, s, t := int64(a[r][col]), int64(Prime), int64(1), int64(0)
		for v > 0 {
			q := u / v
			u, v = v, u-q*v
			s, t = t, s-q*t
		}
		inv := (s + Prime) % Prime
		for k := r + 1; k < len(a); k++ {
			m := inv * int64(a[k][col]) % Prime
			for j := col; j < len(a[k]); j++ {
				a[k][j] = int((int64(a[k][j]) + Prime - m*int64(a[r][j])%Prime) % Prime)
			}
		}
		r++
	}
	return r
}
func scores(a []uint16, s Shape, mask []bool) (rank, cost int) {
	m, k, h, w := s.Rows, s.Cols, s.Height, s.Width
	for i := range m / h {
		for q := range w {
			var v [][]int
			for j := range k / w {
				if mask[i*(k/w)+j] {
					x := make([]int, h)
					for p := range h {
						x[p] = int(a[(i*h+p)*k+j*w+q])
					}
					v = append(v, x)
				}
			}
			r := rankOf(v)
			rank += r
			cost += r * (h + len(v) - r)
		}
	}

	for j := range k / w {
		for p := range h {
			var v [][]int
			for i := range m / h {
				if !mask[i*(k/w)+j] {
					x := make([]int, w)
					for q := range w {
						x[q] = int(a[(i*h+p)*k+j*w+q])
					}
					v = append(v, x)
				}
			}
			r := rankOf(v)
			rank += r
			cost += r * (w + len(v) - r)
		}
	}
	return
}

type point struct{ rank, among, cost int }

func bruteSplit(a []uint16, s Shape) point {
	z := point{math.MaxInt, math.MaxInt, math.MaxInt}
	mask := make([]bool, (s.Rows/s.Height)*(s.Cols/s.Width))
	if len(mask) > 16 {
		panic("test case too large")
	}
	for cut := 0; cut < 1<<len(mask); cut++ {
		for j := range mask {
			mask[j] = cut>>j&1 != 0
		}
		r, c := scores(a, s, mask)
		if r < z.rank {
			z.rank = r
			z.among = c
		} else if r == z.rank {
			z.among = min(c, z.among)
		}
		z.cost = min(c, z.cost)
	}
	return z
}
func bitsOf(text string) []uint16 {
	var a []uint16
	for _, r := range text {
		if r == '0' || r == '1' {
			a = append(a, uint16(r-'0'))
		}
	}
	return a
}
func TestDifferentObjectives(t *testing.T) {
	a := bitsOf("000000010 101011000 000000000 000100101 111100000 110000101 111101100 000010001 101000000")
	s := Shape{9, 9, 3, 3}
	if x := bruteSplit(a, s); x != (point{14, 49, 48}) {
		t.Fatal("rank vs price", x)
	}
	for _, v := range []struct{ mask, r, p int }{{276, 14, 49}, {116, 15, 48}} {
		cut := make([]bool, 9)
		for i := range cut {
			cut[i] = v.mask>>i&1 != 0
		}
		_, stats, err := Compile(a, s, Split{ByRow: cut})
		if err != nil || stats.Rank != v.r || stats.Multiplies != v.p {
			t.Fatal(v, stats, err)
		}
	}
	checkSmall(t, a, s)
}
