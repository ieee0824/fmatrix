package hierarchy

import (
	"math/rand/v2"
	"testing"
)

// Each column has at most h corrections and every row has an
// uncorrected position. The first h exceptional rows have pairwise
// disjoint sets of uncorrected positions. Choose different inner
// indices in each group to hide the second direction too.
func concentrated(b, h int) []int64 {
	m, n := b/2, b*b
	rng := rand.New(rand.NewPCG(133, uint64(b)))
	value := func() int64 { return 2 + rng.Int64N(90000000) }
	w := make([]int64, 4*b*m*m)
	d := make([]int64, 2*b*n)
	for i := range d {
		d[i] = value()
	}
	for p := range 4 * b {
		for j := range m {
			v := value()
			if j == 0 {
				v = 1
			}
			for i := range m {
				x := v
				if i < h && j%h != i || i >= h && i == j {
					x += value()
				}
				w[(p*m+i)*m+j] = x
			}
		}
	}
	axes := func() []int {
		z := make([]int, 0, n)
		first := make([]bool, n)
		for g := range 2 {
			for i := range h {
				pos := g*n/2 + i*b + i
				z = append(z, pos)
				first[pos] = true
			}
		}
		for _, p := range rng.Perm(n) {
			if !first[p] {
				z = append(z, p)
			}
		}
		return z
	}
	rows, cols := axes(), axes()
	a := make([]int64, n*n)
	for r, x := range rows {
		i, p, g := x/b, x%b, x/b/m
		for c, y := range cols {
			j, q, k := y/b, y%b, y/b/m
			if g == k {
				a[r*n+c] = d[i*n+p*b+q] * w[((g*b+q)*m+i%m)*m+j%m]
			} else {
				a[r*n+c] = d[(b+j)*n+p*b+q] * w[(((2+k)*b+p)*m+j%m)*m+i%m]
			}
		}
	}
	return a
}

func TestConcentratedExceptions(t *testing.T) {
	for _, tc := range [][2]int{{12, 2}, {18, 4}} {
		b, h := tc[0], tc[1]
		n := b * b
		a := concentrated(b, h)
		v := view{a, n, false}
		all := serial(n)
		for side := range 2 {
			for i := range 2 * h {
				for j := range i {
					if v.sweep(j, i, b/2, all).repeated {
						t.Fatal("early hint", b, side, i, j)
					}
				}
			}
			if _, ok := v.minor(all, all, b/2, true); ok {
				t.Fatal("few lines sufficed", tc, side)
			}
			if _, ok := v.seed(all, all, b/2, true); !ok {
				t.Fatal("missing corner", tc, side)
			}
			v = v.transpose()
		}
		for _, mode := range []Search{Minors, Votes, Auto} {
			p, err := CompileWith(a, n, Options{Search: mode})
			if err != nil || p.Stats().Levels != 1 {
				t.Fatal("missed", tc, mode, p.Stats(), err)
			}
			check(t, a, p, 3, false)
		}
	}
}

func TestCornerAgainstRandomPermutations(t *testing.T) {
	rng := rand.New(rand.NewPCG(133, 88))
	for _, b := range []int{6, 8, 10, 14} {
		n := b * b
		for h := 1; 2*h < b/2; h++ {
			for range 12 {
				v := view{sample(b, h, rng), n, false}
				for range 2 {
					// Inspect only the restricted rectangle.
					rows, cols := rng.Perm(n), rng.Perm(n)
					found := false
					for i := 1; i <= b+b/2 && !found; i++ {
						for j := range i {
							if v.sweep(rows[j], rows[i], b/2, cols[:2*b+1]).repeated {
								found = true
								break
							}
						}
					}
					if !found {
						t.Fatal("no minor", b, h)
					}
					v = v.transpose()
				}
			}
		}
	}
}
