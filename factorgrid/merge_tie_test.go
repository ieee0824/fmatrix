package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// The oracle below enumerates all common trees and every subset of
// definitions to inline. It measures the expanded operand lists directly.
// It never counts consecutive pairs or constructs a conflict graph.
type tieTestTree struct {
	leaf        int
	left, right *tieTestTree
}

func tieTestTrees(l, h int) []*tieTestTree {
	if l+1 == h {
		return []*tieTestTree{{leaf: l}}
	}
	var out []*tieTestTree
	for k := l + 1; k < h; k++ {
		for _, a := range tieTestTrees(l, k) {
			for _, b := range tieTestTrees(k, h) {
				out = append(out, &tieTestTree{left: a, right: b})
			}
		}
	}
	return out
}

type tieOraclePrice struct{ adds, words, extra int }

func tieTestOptimum(a []int64, r, d int) (tieOraclePrice, tieOraclePrice) {
	type atom struct {
		col int
		val int64
	}
	// Zero is empty, negative IDs are input atoms, positive IDs are sums.
	atoms := make(map[atom]int)
	ids := make([]int, len(a))
	for j, x := range a {
		if x != 0 {
			k := atom{j % d, x}
			if atoms[k] == 0 {
				atoms[k] = -1 - len(atoms)
			}
			ids[j] = atoms[k]
		}
	}
	fold := tieOraclePrice{adds: math.MaxInt}
	trim := fold
	for _, t := range tieTestTrees(0, d) {
		defs := [][2]int{{}}
		var wire func(*tieTestTree, int) int
		wire = func(v *tieTestTree, i int) int {
			if v.left == nil {
				return ids[i*d+v.leaf]
			}
			x, y := wire(v.left, i), wire(v.right, i)
			if x == 0 || y == 0 {
				return x + y
			}
			ends := [2]int{x, y}
			for j, pair := range defs {
				if pair == ends {
					return j
				}
			}
			defs = append(defs, ends)
			return len(defs) - 1
		}
		roots := make([]int, r)
		for i := range r {
			roots[i] = wire(t, i)
		}
		g := len(defs) - 1
		if g > fold.adds {
			continue
		}
		length := make([]int, g+1)
		size := func(x int) int {
			if x < 0 {
				return 1
			}
			return length[x]
		}
		for mask := 0; mask < 1<<g; mask++ {
			words, adds := r, 0 // even an empty output has one length
			for j := 1; j <= g; j++ {
				n := size(defs[j][0]) + size(defs[j][1])
				if mask&(1<<(j-1)) == 0 {
					length[j] = n
				} else {
					length[j] = 1
					words += 1 + n
					adds += n - 1
				}
			}
			for _, x := range roots {
				n := size(x)
				words += n
				adds += max(0, n-1)
			}
			p := tieOraclePrice{g, words, adds - g}
			if adds == g && (g < fold.adds || g == fold.adds && words < fold.words) {
				fold = p
			}
			if g < trim.adds || g == trim.adds && (words < trim.words ||
				words == trim.words && p.extra < trim.extra) {
				trim = p
			}
		}
	}
	return fold, trim
}

// Supply the same logical outputs in either build direction, reversing
// the term order so that neither row grouping nor column order is given.
func tieTestInput(a []int64, r, d int, byRows bool) ([]MergeTerm, []int64, int, int) {
	m, n := r, d
	if byRows {
		m, n = n, m
	}
	raw := make([]int64, len(a))
	var terms []MergeTerm
	for j, x := range a {
		if x != 0 {
			u, v := j/d, j%d
			if byRows {
				u, v = v, u
			}
			raw[u*n+v] = x
			terms = append(terms, MergeTerm{Row: u, Col: v, Value: x})
		}
	}
	slices.Reverse(terms)
	return terms, raw, m, n
}

func tieTestCompare(t *testing.T, a []int64, r, d int, byRows bool, rng *rand.Rand) {
	t.Helper()
	fold, trim := tieTestOptimum(a, r, d)
	terms, raw, m, n := tieTestInput(a, r, d, byRows)
	before := slices.Clone(terms)
	active, used := make([]bool, d), make([]bool, d)
	h := 0
	for i := 0; i < r; i++ {
		num := 0
		row := a[i*d : (i+1)*d]
		for j, x := range row {
			if x != 0 {
				used[j] = true
				num++
			}
		}
		if num > 0 {
			h++
		}
		if num > 1 {
			for j, x := range row {
				active[j] = active[j] || x != 0
			}
		}
	}
	k, correction := 0, 0
	if byRows {
		correction = h
	}
	for i, b := range active {
		if b {
			k++
		}
		if byRows && used[i] {
			correction--
		}
	}
	for _, mode := range []MergeTapeMode{MergeFoldTape, MergeTrimTape} {
		want := fold
		if mode == MergeTrimTape {
			want = trim
		}
		opt := MergeSearchOptions{ByRows: byRows}
		p, z, err := CompileMergeTie(terms, m, n, mode, opt)
		if err != nil || p == nil || p.Rows() != m || p.Cols() != n || !slices.Equal(terms, before) {
			t.Fatal("compile", a, r, d, mode, byRows, err)
		}
		q, err := p.Tape(mode)
		if err != nil {
			t.Fatal(err)
		}
		y := q.Layout()
		keep := (want.words + want.extra - want.adds - h - r) / 2
		if z.Mode != mode || z.Active != k || z.Nonempty != h || z.Splits != uint64(k*k*k-k)/6 ||
			p.program.adds != want.adds || z.Additions != want.adds+correction ||
			z.Additions != p.Stats().Additions || q.Stats().Additions != z.Additions+want.extra ||
			z.FoldNamed != keep || z.Named != keep-want.extra || z.Named != y.Named ||
			z.Extra != want.extra || z.Extra != y.Extra || y.Upper != y.Extra ||
			z.References != y.References || z.Headers != y.Headers || z.References+z.Headers != want.words {
			t.Fatal("oracle mismatch", a, r, d, mode, byRows, want, z, y, p.Stats(), q.Stats())
		}
		if rng != nil {
			if p.WorkLen() > 0 { // checkArithmetic probes a one-word shortage.
				checkArithmetic(t, raw, m, n, rng, p)
			}
			checkArithmetic(t, raw, m, n, rng, q)
		}
	}
}

func TestMergeTieAllFourByFour(t *testing.T) {
	// All multisets of four rows from the 15 binary rows with at most
	// three terms, including the empty row. Five tree shapes each.
	a := make([]int64, 16)
	total := 0
	var visit func(int, int)
	visit = func(row, first int) {
		if row == 4 {
			tieTestCompare(t, a, 4, 4, total%2 != 0, nil)
			total++
			return
		}
		for m := first; m < 15; m++ {
			for j := range 4 {
				a[4*row+j] = int64(m >> (3 - j) & 1)
			}
			visit(row+1, m)
		}
	}
	visit(0, 0)
	if total != 3060 {
		t.Fatal(total)
	}
}

func TestMergeTieSignedAndTranspose(t *testing.T) {
	rng := rand.New(rand.NewPCG(1181, 3097))
	values := []int64{1, -1, 1, 2, -3, math.MinInt64, math.MaxInt64}
	for range 100 {
		r, d := 1+rng.IntN(5), 1+rng.IntN(6)
		a := make([]int64, r*d)
		for i := range r {
			row := a[i*d : (i+1)*d]
			if i > 0 && rng.IntN(5) == 0 {
				copy(row, a[:d])
				continue
			}
			for range rng.IntN(4) {
				row[rng.IntN(d)] = values[rng.IntN(len(values))]
			}
		}
		for _, tr := range []bool{false, true} {
			tieTestCompare(t, a, r, d, tr, rng)
		}
	}
}

func TestMergeTieDifferentObjectives(t *testing.T) {
	// No primary optimum minimizing Fold also minimizes Trim here.
	var a []int64
	for _, row := range []string{"10100", "00101", "10100", "00110", "01101",
		"01100", "10110", "11100", "00101", "00101"} {
		for _, x := range row {
			a = append(a, int64(x-'0'))
		}
	}
	f, u := tieTestOptimum(a, 10, 5)
	if f != (tieOraclePrice{7, 33, 0}) || u != (tieOraclePrice{7, 32, 3}) {
		t.Fatal(f, u)
	}
	rng := rand.New(rand.NewPCG(197, 57))
	tieTestCompare(t, a, 10, 5, false, rng)
	tieTestCompare(t, a, 10, 5, true, rng)
}

// The five outputs in the introductory example of MERGE_TIE.md.
// Both orientations of the physical matrix encode these same outputs.
func TestMergeTieFiveOutputs(t *testing.T) {
	a := []int64{
		0, 0, 0, 1, 1,
		0, 0, 1, 1, 0,
		0, 0, 1, 1, 1,
		0, 1, 0, 1, 1,
		1, 0, 0, 1, 1,
	}
	f, v := tieTestOptimum(a, 5, 5)
	if f != (tieOraclePrice{5, 17, 0}) || v != f {
		t.Fatal(f, v)
	}
	rng := rand.New(rand.NewPCG(27, 5))
	tieTestCompare(t, a, 5, 5, false, rng)
	tieTestCompare(t, a, 5, 5, true, rng)
}
