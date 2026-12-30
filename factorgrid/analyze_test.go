package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

var permutations = [6][4]int{{0, 1, 2, 3}, {0, 1, 3, 2}, {0, 2, 1, 3}, {0, 2, 3, 1}, {0, 3, 1, 2}, {0, 3, 2, 1}}

// Only the first row and column are fixed. The nine other entries
// are independently 1/2, 1 or 2 in normalized coordinates. Test the
// Cartesian condition in integer exponents, independent of ratios.
func valid4(x [16]int, r, c [4]int) bool {
	for i := range 4 {
		for j := range 4 {
			if x[4*r[i]+c[j]] != x[4*r[i&1]+c[j&1]]+x[4*r[i&2]+c[j&2]] {
				return false
			}
		}
	}
	return true
}

func distinct4(x [16]int) bool {
	for i := range 4 {
		for j := range i {
			dr, dc := false, false
			for k := range 4 {
				dr = dr || x[4*i+k] != x[4*j+k]
				dc = dc || x[4*k+i] != x[4*k+j]
			}
			if !dr || !dc {
				return false
			}
		}
	}
	return true
}

func TestNormalized4(t *testing.T) {
	clean, decomposable := 0, 0
	for id := range 19683 {
		var x [16]int
		k := id
		for i := 1; i < 4; i++ {
			for j := 1; j < 4; j++ {
				x[4*i+j] = k%3 - 1
				k /= 3
			}
		}
		var a [16]int64
		for i, w := range x {
			a[i] = 1 << (w + 1)
		}
		d, err := Analyze(a[:], 4, 4)
		if err != nil {
			t.Fatal(id, err)
		}
		ok := distinct4(x)
		if ok != (d.Height == 4 && d.Width == 4) {
			t.Fatal("proportions", id, d)
		}
		if !ok {
			continue
		}
		clean++
		count := 0
		for _, r := range permutations {
			for _, c := range permutations {
				if valid4(x, r, c) {
					count++
				}
			}
		}
		if count != 0 && count != 2 || len(d.Axes) != 1+count/2 {
			t.Fatal(id, count, d)
		}
		if count != 0 {
			decomposable++
			var r, c [4]int
			for i := range 4 {
				r[d.Row[i]] = i
				c[d.Col[i]] = i
			}
			if !valid4(x, r, c) {
				t.Fatal("coordinates", id, d)
			}
		}
	}
	if clean != 13584 || decomposable != 36 {
		t.Fatal(clean, decomposable)
	}
	t.Log("nonproportional", clean, "nontrivial", decomposable)
}

func planted(rng *rand.Rand, axes []Axis, extraR, extraC int) ([]int64, int, int) {
	m, n := 1, 1
	for _, x := range axes {
		m *= x.Rows
		n *= x.Cols
	}
	labels := func(n, extra int) []int {
		z := rng.Perm(n + extra)
		for i, j := range z {
			if j >= n {
				z[i] = rng.IntN(n)
			}
		}
		return z
	}
	rr, cc := labels(m, extraR), labels(n, extraC)
	b := make([]int64, len(rr)*len(cc))
	for i, x := range rr {
		for j, y := range cc {
			v := int64((i%11 + 1) * (j%7 + 1))
			if (i%3 == 0) != (j%4 == 0) {
				v = -v
			}
			u, w := x, y
			for _, g := range axes {
				// For prime dimensions each factor is irreducible. No
				// nontrivial row or column pair is proportional.
				v *= int64(1 + (u%g.Rows)*(w%g.Cols))
				u /= g.Rows
				w /= g.Cols
			}
			b[i*len(cc)+j] = v
		}
	}
	return b, len(rr), len(cc)
}
func TestRectangular(t *testing.T) {
	rng := rand.New(rand.NewPCG(188, 41))
	for _, axes := range [][]Axis{
		nil, {{3, 2}, {2, 3}}, {{2, 5}, {5, 2}}, {{2, 2}, {3, 2}, {2, 5}}, {{3, 5}, {7, 2}, {2, 3}}, {{2, 2}, {2, 2}, {2, 2}, {2, 2}},
	} {
		want := slices.Clone(axes)
		slices.SortStableFunc(want, earlier)
		for z := range 40 {
			a, m, n := planted(rng, axes, z%4, z%7)
			d, err := Analyze(a, m, n)
			if err != nil || !slices.Equal(d.Axes, want) || d.Row[0] != 0 || d.Col[0] != 0 {
				t.Fatal(axes, z, d, err)
			}
		}
	}
}
