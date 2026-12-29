package mixedrank

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Independent Q oracle. Try every pivot subset; removing a pivot
// and inserting a dependent vector preserves rank iff the coefficient
// of that pivot in this vector was nonzero.
func oracleBundle(v [][]int, dim int) (int, int, int) {
	rank := func(v [][]int) int {
		a := make([][]int, len(v))
		for i := range v {
			a[i] = slices.Clone(v[i])
		}
		return rankOf(a)
	}
	r := rank(v)
	p := r * (dim + len(v) - r)
	if r == 0 || r == len(v) {
		return r, p, p
	}
	best := p
	for mask := 0; mask < 1<<len(v); mask++ {
		if bits.OnesCount(uint(mask)) != r {
			continue
		}
		var pivots [][]int
		for j, x := range v {
			if mask>>j&1 != 0 {
				pivots = append(pivots, x)
			}
		}
		if rank(pivots) != r {
			continue
		}
		cost := dim * r
		for j, x := range v {
			if mask>>j&1 != 0 {
				continue
			}
			for h, y := range pivots {
				pivots[h] = x
				if rank(pivots) == r {
					cost++
				}
				pivots[h] = y
			}
		}
		best = min(best, cost)
	}
	return r, p, best
}
func oracleCosts(a []uint16, d Shape, mask []bool) (r, p, q int) {
	return oracleApply(a, d, mask, oracleBundle)
}
func oracleApply(a []uint16, d Shape, mask []bool, cost func([][]int, int) (int, int, int)) (r, p, q int) {
	nr, nc := d.Rows/d.Height, d.Cols/d.Width
	take := func(v [][]int, dim int) {
		i, j, k := cost(v, dim)
		r += i
		p += j
		q += k
	}
	for i := range nr {
		for t := range d.Width {
			var v [][]int
			for j := range nc {
				if !mask[i*nc+j] {
					continue
				}
				col := make([]int, d.Height)
				for z := range col {
					col[z] = int(a[(i*d.Height+z)*d.Cols+j*d.Width+t])
				}
				v = append(v, col)
			}
			take(v, d.Height)
		}
	}

	for j := range nc {
		for t := range d.Height {
			var v [][]int
			for i := range nr {
				if mask[i*nc+j] {
					continue
				}
				row := make([]int, d.Width)
				for z := range row {
					row[z] = int(a[(i*d.Height+t)*d.Cols+j*d.Width+z])
				}
				v = append(v, row)
			}
			take(v, d.Width)
		}
	}
	return
}

func TestEquality(t *testing.T) {
	dims := []Shape{{4, 6, 2, 2}, {6, 6, 2, 2}, {6, 8, 3, 2}, {6, 8, 3, 4}, {3, 10, 3, 2}, {6, 4, 1, 4}, {4, 8, 4, 1}, {8, 2, 2, 1}, {6, 12, 3, 3}}
	rng := rand.New(rand.NewPCG(20261229, 108))
	var total, sparse, dense, fixQ, fixP, restricted int
	for rep := range 1000 {
		d := dims[rep%len(dims)]
		a := make([]uint16, d.Rows*d.Cols)
		for j := range a {
			a[j] = uint16(rng.IntN([]int{1, 2, 2, 3, 7, Prime, 4}[rep%7]))
		}
		if rep%5 == 2 {
			for j := range a {
				a[j] = 1 + a[j]%(Prime-1)
			}
		}
		split, _, err := Assign(a, d, Options{Mode: Exact})
		if err != nil {
			t.Fatal(err)
		}
		z, err := Attain(a, d)
		if err != nil {
			t.Fatal(err)
		}
		y, err := AttainAtRank(a, d, split.Witness)
		if err != nil || y.Lower != z.Lower {
			t.Fatal(err, d, y, z)
		}
		var hitP, hitQ [2]bool
		for mask := 0; mask < 1<<len(split.ByRow); mask++ {
			r, p, q := oracleCosts(a, d, maskAt(len(split.ByRow), mask))
			total++
			if r < len(split.Witness) || q > p || q < z.Lower {
				t.Fatal(d, a, r, p, q, z)
			}

			for k := range 2 {
				if k != 0 && r != len(split.Witness) {
					continue
				}
				hitP[k] = hitP[k] || p == z.Lower
				hitQ[k] = hitQ[k] || q == z.Lower
			}
		}
		_, preP, preQ := oracleCosts(a, d, z.Plain)
		if hitP[0] {
			dense++
			if preP > z.Lower {
				fixP++
			}
		}
		if hitQ[0] {
			sparse++
			if preQ > z.Lower {
				fixQ++
			}
		}
		if hitQ[1] {
			restricted++
		}
		for mode, c := range []Equality{z, y} {
			if (c.Sparse != nil) != hitQ[mode] || (c.Dense != nil) != hitP[mode] {
				t.Fatal("wrong feasibility", rep, a, d, mode, c, hitQ, hitP)
			}
			for k, mask := range [][]bool{c.Sparse, c.Dense} {
				if mask == nil {
					continue
				}
				p, st, err := Compile(a, d, Split{ByRow: mask})
				if err != nil || p.Sparse().Multiplies() != z.Lower || k == 1 && st.Multiplies != z.Lower || mode == 1 && st.Rank != len(split.Witness) {
					t.Fatal("wrong assignment", d, a, c, mode, k, mask, st, err)
				}
			}
		}
	}
	t.Log("masks", total, "Q hits", sparse, "P hits", dense, "Q recovered", fixQ, "P recovered", fixP, "Q hits at minimum rank", restricted)
}

func TestBinaryClauses(t *testing.T) {
	rng := rand.New(rand.NewPCG(108, 911))
	for range 1600 {
		n := 1 + rng.IntN(9)
		c := make(binaryClauses, 2*(2+n))
		c.force(0)
		c.force(3)
		var list []implication
		for range rng.IntN(4*n + 1) {
			i, j := rng.IntN(len(c)), rng.IntN(len(c))
			c.imply(i, j)
			list = append(list, implication{i, j})
		}
		ok := func(mask []bool) bool {
			v := func(t int) bool {
				i := t / 2
				return (i == 0 || i > 1 && mask[i-2]) == (t%2 == 0)
			}
			for _, e := range list {
				if v(e.u) && !v(e.v) {
					return false
				}
			}
			return true
		}
		want := false
		for mask := 0; mask < 1<<n; mask++ {
			if ok(maskAt(n, mask)) {
				want = true
				break
			}
		}
		sol := c.solution(n)
		if (sol != nil) != want || want && !ok(sol) {
			t.Fatal(n, list, want, sol)
		}
	}
}
