//go:build exhaustive

package mixedrank

import "testing"

func TestAllFour(t *testing.T) {
	d := Shape{4, 4, 2, 2}
	a := make([]uint16, 16)
	need, changed := 0, 0
	var delta [9]int
	for i := 0; i < 1<<16; i++ {
		for j := range a {
			a[j] = uint16(i >> j & 1)
		}
		want := bruteSplit(a, d)
		s, w, err := Assign(a, d, Options{Mode: Exact})
		if err != nil {
			t.Fatal(i, err)
		}
		p, z, err := Compile(a, d, s)
		if err != nil || z.Rank != want.rank || !z.OptimalRank() || z.Lower > want.cost || w.RankCeiling != z.Rank {
			t.Fatal(i, z, w, want)
		}
		checkField(t, p, d, a)
		if w.Augments > 0 {
			need++
		}
		if z.Multiplies > want.cost {
			changed++
		}
		delta[w.Augments]++
	}
	t.Log("4x4 optima", 1<<16, "needing exchanges", need, delta, "nonminimal price", changed)
}

func TestPricesAllFour(t *testing.T) {
	d := Shape{4, 4, 2, 2}
	a := make([]uint16, 16)
	tight, certified, improved, extra := 0, 0, 0, 0
	for i := 0; i < 1<<16; i++ {
		for j := range a {
			a[j] = uint16(i >> j & 1)
		}
		opt := bruteSplit(a, d)
		p := checkCost(t, a, d, Exact, 0)
		if p.Cost == opt.cost {
			tight++
		}
		if p.Optimal() {
			certified++
		}
		if p.Cost < p.StartCost {
			improved++
		}
		if p.Rank > opt.rank {
			extra++
		}
	}
	t.Log("price cases", 1<<16, "at minimum", tight, "certified", certified, "improved", improved, "raised rank", extra)
}

// Here d<=2 for every bundle. Each nonzero dependent uses one
// pivot, so Q = R + (number of assigned nonzero vectors).
func tinyCharge(a []uint16, mask []bool, r int) int {
	for i, row := range mask {
		for t := range 2 {
			off := i/2*8 + i%2*2
			if row {
				if a[off+t] != 0 || a[off+t+4] != 0 {
					r++
				}
			} else if a[off+4*t] != 0 || a[off+4*t+1] != 0 {
				r++
			}
		}
	}
	return r
}

func TestTieOptAllFour(t *testing.T) {
	d := Shape{4, 4, 2, 2}
	a := make([]uint16, 16)
	rp, pq, rq, rescued, reduced, tighter, worse := 0, 0, 0, 0, 0, 0, 0
	for i := range 1 << 16 {
		for j := range a {
			a[j] = uint16(i >> j & 1)
		}
		start, _, err := Assign(a, d, Options{Mode: Exact})
		if err != nil {
			t.Fatal(i, err)
		}
		g, _ := field(a, d)
		f, ok := g.rankFace(start.Witness)
		if !ok {
			t.Fatal(i)
		}
		bestR, bestP, bestQ, atRP, atRQ, atPQ := 17, 17, 17, 17, 17, 17
		for bits := range 16 {
			mask := maskAt(4, bits)
			r, p := scores(a, d, mask)
			q := tinyCharge(a, mask, r)
			value, in := f.eval(mask)
			if in != (r == len(start.Witness)) || in && value != q {
				t.Fatal(i, bits, r, p, q, in, value)
			}
			if r < bestR {
				bestR = r
				atRP = p
				atRQ = q
			} else if r == bestR {
				atRP = min(atRP, p)
				atRQ = min(atRQ, q)
			}
			if p < bestP {
				bestP = p
				atPQ = q
			} else if p == bestP {
				atPQ = min(atPQ, q)
			}
			bestQ = min(bestQ, q)
		}

		if bestR != len(start.Witness) {
			t.Fatal(i, bestR, start)
		}
		if atRP > bestP {
			rp++
		}
		if atRQ > bestQ {
			rq++
		}
		if atPQ > bestQ {
			pq++
		}
		_, before := scores(a, d, start.ByRow)
		if before > bestP && atRP == bestP {
			rescued++
		}
		cut, q, err := WitnessCut(a, d, start.Witness)
		if err != nil || q != atRQ {
			t.Fatal(i, err, q, atRQ)
		}
		if q < tinyCharge(a, start.ByRow, bestR) {
			reduced++
		}
		_, after := scores(a, d, cut.ByRow)
		if after < before {
			tighter++
		}
		if after > before {
			worse++
		}
		s, lb, err := ComponentCut(a, d)
		r, _ := scores(a, d, s.ByRow)
		if err != nil || lb != bestQ || tinyCharge(a, s.ByRow, r) != bestQ {
			t.Fatal(i, s, err, lb, bestQ)
		}
	}
	t.Log("distinct optima R-P", rp, "P-Q", pq, "R-Q", rq, "P recoverable", rescued, "Q reduced", reduced, "P reduced", tighter, "P increased", worse)
	if rp != 416 || rescued != 34506 || pq != 1092 {
		t.Fatal(rp, rescued, pq)
	}
}

func TestAttainAllFour(t *testing.T) {
	d := Shape{4, 4, 2, 2}
	a := make([]uint16, 16)
	var direct, same, extra int
	for i := range 1 << 16 {
		for j := range a {
			a[j] = uint16(i >> j & 1)
		}
		z, err := Attain(a, d)
		if err != nil || z.Sparse == nil {
			t.Fatal(i, z, err)
		}
		s := bruteSplit(a, d)
		if (z.Dense != nil) != (s.cost == z.Lower) {
			t.Fatal(i, z, s)
		}

		if z.Dense != nil {
			_, p := scores(a, d, z.Plain)
			_, p2 := scores(a, d, z.Dense)
			if p2 != z.Lower {
				t.Fatal("dense reconstruction", i, z, p2)
			}
			if p == z.Lower {
				direct++
			} else {
				extra++
			}
			if s.among == z.Lower {
				same++
			}
		}
	}
	t.Log("P lower attained on first cut", direct, "recovered", extra, "also at minimum rank", same)
}
