package mixedrank

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Evaluate all implications and all sparse charges directly on a mask.
func (f face) eval(mask []bool) (int, bool) {
	v := func(i int) bool { return i == 0 || i >= 2 && mask[i-2] }
	for _, e := range f.hard {
		if v(e.u) && !v(e.v) {
			return 0, false
		}
	}
	cost := 0
	for i, c := range f.sparse {
		if mask[i] {
			cost += c.row
		} else {
			cost += c.col
		}
	}
	return cost, true
}

func maskAt(n, index int) []bool {
	mask := make([]bool, n)
	for i := range mask {
		mask[i] = index>>i&1 != 0
	}
	return mask
}

// Count the pivot versus non-pivot disagreements in each line.
func hamming(d Shape, s Split) int {
	nr, nc := d.Rows/d.Height, d.Cols/d.Width
	cost := 0
	for _, row := range []bool{true, false} {
		n, k, span, dim := nr, nc, d.Width, d.Height
		if !row {
			n, k, span, dim = nc, nr, d.Height, d.Width
		}
		pivot := make([]bool, n*k*span)
		for _, p := range s.Witness {
			i := p.Q
			if !row {
				i = p.P
			}
			pivot[p.Block*span+i] = true
			if s.ByRow[p.Block] == row {
				cost += dim
			}
		}
		for i := range n {
			for j := range k {
				e := i*nc + j
				if !row {
					e = j*nc + i
				}
				if s.ByRow[e] != row {
					continue
				}
				for l := range j {
					f := i*nc + l
					if !row {
						f = l*nc + i
					}
					if s.ByRow[f] != row {
						continue
					}
					for t := range span {
						if pivot[e*span+t] != pivot[f*span+t] {
							cost++
						}
					}
				}
			}
		}
	}
	return cost
}

func TestRankFace(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 107))
	dims := []Shape{{4, 4, 2, 2}, {6, 6, 2, 2}, {3, 6, 1, 2}, {6, 6, 3, 3}, {4, 6, 2, 3}, {4, 4, 2, 1}}
	var total, members, reduced int
	for rep := range 480 {
		d := dims[rep%len(dims)]
		a := make([]uint16, d.Rows*d.Cols)
		for i := range a {
			a[i] = uint16(rng.IntN([]int{1, 2, 3, 5, Prime}[rep%5]))
		}
		s, _, err := Assign(a, d, Options{Mode: Exact})
		if err != nil {
			t.Fatal(err)
		}
		g, _ := field(a, d)
		f, ok := g.rankFace(s.Witness)
		if !ok {
			t.Fatal("face rejected")
		}

		cut, bound, err := WitnessCut(a, d, s.Witness)
		if err != nil {
			t.Fatal(err)
		}
		first, ok := f.eval(s.ByRow)
		if !ok || first < bound {
			t.Fatal("initial", s, bound, first)
		}
		if bound < first {
			reduced++
		}
		got := len(a) + 1
		for bits := 0; bits < 1<<len(s.ByRow); bits++ {
			x := Split{ByRow: maskAt(len(s.ByRow), bits), Witness: s.Witness}
			r, c := scores(a, d, x.ByRow)
			q, inside := f.eval(x.ByRow)
			total++
			if r < len(s.Witness) || inside != (r == len(s.Witness)) {
				t.Fatal("membership", a, d, x, r, c, q, inside)
			}
			if !inside {
				continue
			}
			members++
			p, z, err := CompileWitness(a, d, x)
			if err != nil || z.Multiplies != c || c != hamming(d, x) || p.Sparse().Multiplies() != q {
				t.Fatal("cost", err, d, x, z, c, q)
			}
			got = min(got, q)
			checkField(t, p.Sparse(), d, a)
		}
		cost, ok := f.eval(cut.ByRow)
		if !ok || got != bound || cost != bound {
			t.Fatal("not optimal", a, d, s, cut, cost, got, bound)
		}
		if len(s.Witness) > 0 {
			short := s
			short.Witness = short.Witness[1:]
			if _, _, err := WitnessCut(a, d, short.Witness); err != ErrSplit {
				t.Fatal("nonmaximum", err)
			}
			if _, _, err := CompileWitness(a, d, short); err != ErrSplit {
				t.Fatal("not spanning", err)
			}
		}
	}
	t.Log("checked", total, "rank optima", members, "strict improvements", reduced)
}

func TestWitnessChoice(t *testing.T) {
	d := Shape{4, 4, 2, 1}
	raw := []int64{2, 4, 3, 5, 3, 6, 4, 7, 2, 6, 3, 8, 3, 9, 4, 11}
	a := Project(raw)
	for i, w := range [][]Pair{
		{{0, 0, 0}, {2, 0, 0}, {4, 1, 0}, {6, 1, 0}},
		{{2, 0, 0}, {3, 0, 0}, {6, 1, 0}, {7, 1, 0}},
	} {
		s, q, err := WitnessCut(a, d, w)
		if err != nil || q != 14+2*i || !slices.Equal(s.ByRow, maskAt(8, 255)) {
			t.Fatal(i, w, s, q, err)
		}
		p, z, err := CompileWitness(a, d, s)
		if err != nil || !z.OptimalRank() || p.Sparse().Multiplies() != q {
			t.Fatal(err, s, q, z)
		}
		checkField(t, p.Sparse(), d, a)
		k, st, err := CompileWitnessLifted(raw, d, s)
		if err != nil || st.Fallbacks != 0 || k.Sparse().Multiplies() != q {
			t.Fatal("lift", err, st)
		}
		y, x := make([]int64, 4), []int64{-1, 2, 3, 4}
		if err := k.Sparse().Mul(y, x, 1, make([]int64, k.WorkLen())); err != nil {
			t.Fatal(err)
		}
		for j, v := range y {
			var want int64
			for h, u := range x {
				want += u * raw[4*j+h]
			}
			if v != want {
				t.Fatal(v, want)
			}
		}
	}
}

func TestDifferentOptima(t *testing.T) {
	d := Shape{6, 6, 2, 2}
	a := make([]uint16, 0, 36)
	for _, ch := range "112121212222122211222212221211111121" {
		a = append(a, uint16(ch-'0'))
	}
	var rows [][]int
	for i := range 6 {
		v := make([]int, 6)
		for j := range v {
			v[j] = int(a[i*6+j])
		}
		rows = append(rows, v)
	}
	if rankOf(rows) != 6 {
		t.Fatal("singular")
	}
	var r, p, q []int
	for bits := 0; bits < 512; bits++ {
		x, z, err := Compile(a, d, Split{ByRow: maskAt(9, bits)})
		if err != nil {
			t.Fatal(err)
		}
		tr := [3]int{z.Rank, z.Multiplies, x.Sparse().Multiplies()}
		if tr[0] < 11 || tr[1] < 31 || tr[2] < 30 {
			t.Fatal(bits, tr)
		}
		if tr[0] == 11 {
			r = append(r, bits)
			if tr != [3]int{11, 34, 31} {
				t.Fatal(bits, tr)
			}
		}
		if tr[1] == 31 {
			p = append(p, bits)
			if tr != [3]int{13, 31, 31} {
				t.Fatal(bits, tr)
			}
		}
		if tr[2] == 30 {
			q = append(q, bits)
			if tr != [3]int{12, 32, 30} {
				t.Fatal(bits, tr)
			}
		}
	}
	if !slices.Equal(r, []int{0}) || !slices.Equal(p, []int{14, 30, 158, 222}) || !slices.Equal(q, []int{6}) {
		t.Fatal(r, p, q)
	}
	checkSparseOpt(t, a, d, 30)
}

func TestWitnessSwitch(t *testing.T) {
	d := Shape{8, 8, 2, 2}
	a := []uint16{
		1, 3, 2, 6, 2, 5, 3, 8,
		2, 4, 4, 8, 3, 6, 5, 10,
		1, 1, 9, 15, 12, 20, 8, 10,
		2, 4, 20, 5, 20, 20, 15, 9,
		1, 2, 12, 20, 6, 10, 8, 10,
		1, 2, 20, 5, 5, 5, 15, 9,
		1, 4, 12, 20, 15, 25, 12, 15,
		3, 6, 12, 3, 20, 20, 5, 3}
	var v [][]int
	for i := range 8 {
		row := make([]int, 8)
		for j := range row {
			row[j] = int(a[8*i+j])
		}
		v = append(v, row)
	}
	if rankOf(v) != 8 {
		t.Fatal("singular")
	}
	w := []Pair{{4, 0, 0}, {8, 0, 0}, {4, 1, 1}, {9, 0, 0}, {9, 1, 1}, {14, 0, 0}, {14, 1, 1}, {15, 0, 0}, {15, 1, 1}}
	for i := range 2 {
		h := append(slices.Clone(w), Pair{1 + i, 0, 0}, Pair{1 + i, 1, 1}, Pair{2 + i, 0, 0}, Pair{2 + i, 1, 1})
		s, q, err := WitnessCut(a, d, h)
		if err != nil || q != 48+i || !slices.Equal(s.ByRow, maskAt(16, 15-i)) {
			t.Fatal(i, s, q, err)
		}
		g, _ := field(a, d)
		f, _ := g.rankFace(h)
		for j := range 1 << 16 {
			mask := maskAt(16, j)
			cost, ok := f.eval(mask)
			if ok != (j == 14 || j == 15) {
				t.Fatal(i, j, cost, ok)
			}

			if ok {
				p, z, err := CompileWitness(a, d, Split{mask, h})
				if err != nil || z.Rank != 13 || z.Multiplies != 35+j || p.Sparse().Multiplies() != cost || j == 14 && cost != 49 || j == 15 && cost != 48+2*i {
					t.Fatal(i, j, err, z, cost)
				}
				checkField(t, p.Sparse(), d, a)
			}
		}
	}
}
