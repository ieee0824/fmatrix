package productgrid

import (
	"math"
	"slices"
	"testing"
)

func TestFusedPairs(t *testing.T) {
	for _, axes := range [][]Axis{
		{{2, 1}, {2, 1}}, {{2, 2}, {2, 2}}, {{2, 1}, {2, 2}}, {{7, 1}}, {{4, 2}, {3, 1}},
		{{2, 1}, {3, 2}, {2, 1}, {2, 2}, {4, 1}, {2, 2}, {2, 1}},
		{{2, 3}, {2, 1}, {2, 3}, {2, 2}, {2, 3}, {2, 3}, {2, 2}, {2, 1}},
	} {
		a, n := generate(axes, 177)
		p, e := Compile(a, n)
		if e != nil {
			t.Fatal(axes, e)
		}
		count := make(map[int64]int)
		fixed := Stats{Order: n, Axes: len(axes), Multiplies: 2 * n}
		for _, g := range axes {
			if g.Width == 2 {
				count[g.Delta]++
				continue
			}
			fixed.Additions += 2*n - n/g.Width
			if g.Delta > 1 {
				fixed.Multiplies += n
			}
		}
		for _, r := range []Fusion{FuseShared, FuseDirect, FuseOuter, FuseMinOps} {
			f, e := p.DirectPairs().FusePairs(r)
			if e != nil {
				t.Fatal(e)
			}
			s, tiles := fixed, 0
			for d, k := range count {
				if k%2 != 0 {
					if d == 1 {
						s.Additions += 3 * (n / 2)
					} else {
						s.Additions += n
						s.Multiplies += n
					}
				}
				tiles += k / 2
				q := k / 2 * (n / 4)
				switch {
				case r == FuseDirect:
					s.Additions += 8 * q
					s.Multiplies += 8 * q
				case r == FuseOuter || r == FuseMinOps && d > 1:
					s.Additions += 7 * q
					s.Multiplies += 6 * q
				default:
					s.Additions += 12 * q
					if d > 1 {
						s.Multiplies += 8 * q
					}
				}
			}
			if s != f.Stats() || f.Tiles() != tiles || f.WorkLen() != n || f.RetainedBytes() < uint64(2*8*n) {
				t.Fatal(axes, r, s, f.Stats(), tiles)
			}
			checkProducts(t, a, n, f)
			out, x, w := make([]int64, n), make([]int64, n), make([]int64, n)
			if e := f.Mul(out, x, 1, w[:n-1]); e != ErrWork {
				t.Fatal(e)
			}
			if e := f.Mul(out, x, 0, w); e != ErrShape {
				t.Fatal(e)
			}
			if v := testing.AllocsPerRun(5, func() {
				if e := f.Mul(out, x, 1, w); e != nil {
					panic(e)
				}
			}); v != 0 {
				t.Fatal(v)
			}
		}
		if _, err := p.FusePairs(255); err != ErrShape {
			t.Fatal(err)
		}
	}
}
func TestFusedBasis(t *testing.T) {
	// Include intermediate word overflow and an extreme q in the local
	// algebra checks. Not every such q^2 fits in a dense signed input.
	for _, q := range []int64{2, 3, 4, 5, 8, 17, 973, 3037000499, math.MaxInt64} {
		for _, s := range []int{1, 2, 5, 8} {
			n := s * 8
			for k := range n {
				v := make([]int64, n)
				v[k] = 1
				want := make([]int64, n)
				for i := range 4 {
					z := int64(1)
					for _, mask := range []int{1, 2} {
						if ((k/s)^i)&mask == 0 {
							z *= q
						}
					}
					want[k/(4*s)*(4*s)+i*s+k%s] = z
				}
				for _, r := range []Fusion{FuseDirect, FuseShared, FuseOuter} {
					got := slices.Clone(v)
					twostep{q, q*q - 1, r}.apply(got, s)
					if !slices.Equal(got, want) {
						t.Fatal(q, s, k, r, want, got)
					}
				}
			}
		}
	}
}
