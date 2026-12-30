package main

import (
	"bytes"
	"encoding/csv"
	"math/rand/v2"
	"slices"
	"testing"
)

// Dense reference: no implicit zeros, class IDs, reusable histograms,
// sparse ordering or skipped columns.
func directScore(f fixture, t result) (weight, rowMax, colMax, edgeMax uint64) {
	m, n := len(f.left), len(f.right)
	rows, cols := make([]uint64, m), make([]uint64, n)
	var l, r uint64
	for _, w := range f.left {
		l += w
	}
	for _, w := range f.right {
		r += w
	}
	for i := range m {
		for j := range n {
			if f.dense[i*n+j] != t.u[i]+t.v[j] {
				weight += f.left[i] * f.right[j]
				rows[i] += f.right[j]
				cols[j] += f.left[i]
			}
		}
	}
	for i := range m {
		for j := range n {
			rowMax = max(rowMax, rows[i]*l)
			colMax = max(colMax, cols[j]*r)
			if f.dense[i*n+j] != t.u[i]+t.v[j] {
				edgeMax = max(edgeMax, rows[i]*l+cols[j]*r)
			}
		}
	}
	return
}

func checkCandidate(t *testing.T, f fixture, p *problem, z result) {
	t.Helper()
	loss, r, c, h := directScore(f, z)
	if loss != z.weight || r != z.rowMax || c != z.colMax || h != z.edgeMax {
		t.Fatalf("%s: got %+v want %d %d %d %d", f.name, z, loss, r, c, h)
	}
	if _, _, err := f.verify(p, z); err != nil {
		t.Fatal(err)
	}
}

func TestOffsetsFixtures(t *testing.T) {
	for _, name := range []string{"affine", "fanout", "spikes", "single", "cross", "boundary", "past-boundary", "weighted", "product", "column-win", "tight", "balanced-tight"} {
		f := sample(name, 32)
		slices.Reverse(f.sparse)
		p, err := denseProblem(f.left, f.right, f.dense)
		if err != nil {
			t.Fatal(err)
		}
		q, err := sparseProblem(f.left, f.right, f.sparse)
		if err != nil {
			t.Fatal(err)
		}
		if p.prep.reads != uint64(len(f.dense)) || q.prep.reads != uint64(len(f.sparse)) {
			t.Fatal(name, p.prep, q.prep)
		}
		for _, method := range []string{"keep", "rows", "columns", "row-anchor", "column-anchor", "row-then-column", "column-then-row"} {
			x, y := p.candidate(method), q.candidate(method)
			checkCandidate(t, f, p, x)
			checkCandidate(t, f, q, y)
			if !slices.Equal(x.u, y.u) || !slices.Equal(x.v, y.v) || x.weight != y.weight {
				t.Fatal(name, method, x, y)
			}
		}
		x := p.solve()
		checkCandidate(t, f, p, x)
		early := p.choose(true)
		checkCandidate(t, f, p, early)
		if early.weight != x.weight || early.work.keys > x.work.keys {
			t.Fatal(name, x, early)
		}
		if name == "single" && (early.work.keys != 0 || early.work.terms != 2) {
			t.Fatal(early.work)
		}
		b := p.balanced(early)
		checkCandidate(t, f, p, b)
		if b.weight > x.weight || b.weight > p.candidate("columns").weight || b.weight > p.candidate("rows").weight {
			t.Fatal(name, x, b)
		}
		switch name {
		case "column-win":
			if x.weight != 8 || b.weight != 7 || p.candidate("columns").weight != 7 {
				t.Fatal(x, b)
			}
		case "tight":
			if x.weight != 167874 || b.weight != 106466 {
				t.Fatal(x, b)
			}
		case "cross":
			if x.edgeMax != 50 || x.rowMax+x.colMax != 80 || x.certificate(p.total) != "optimal" {
				t.Fatal(x)
			}
		case "boundary":
			if x.weight != 4 || x.certificate(p.total) != "optimal" {
				t.Fatal(x)
			}
			y := result{u: []int64{1, 1, 0, 0}, v: []int64{-1, -1, 0, 0}}
			p.score(&y)
			if y.weight != x.weight || y.edgeMax != x.edgeMax {
				t.Fatal(x, y)
			}
		case "past-boundary":
			keep := p.candidate("keep")
			if keep.weight != 24 || keep.certificate(p.total) != "open" || x.weight > 8 {
				t.Fatal(keep, x)
			}
		case "weighted":
			best, _ := exact3(f.dense, f.left, f.right)
			if best != 2 || x.weight != 3 || x.certificate(p.total) != "open" {
				t.Fatal(x, best)
			}
		case "fanout":
			if x.weight != 32*16*16 || x.certificate(p.total) != "unique" {
				t.Fatal(x)
			}
		case "affine", "spikes":
			if x.weight != 32 || x.certificate(p.total) != "unique" {
				t.Fatal(name, x)
			}
		}
	}
}

func TestOffsetsDenseModes(t *testing.T) {
	rng := rand.New(rand.NewPCG(52, 777))
	special := []int64{0, 1, -1, 1<<63 - 1, -1 << 63}
	for trial := range 85 {
		m, n := 1+rng.IntN(30), 1+rng.IntN(32)
		f := fixture{left: ones(m), right: ones(n), dense: make([]int64, m*n)}
		shift := make([]int64, n)
		for i := range m {
			f.left[i] = uint64(1 + rng.IntN(9))
		}
		for j := range n {
			f.right[j] = uint64(1 + rng.IntN(8))
			shift[j] = special[rng.IntN(len(special))]
		}
		for i := range f.dense {
			if rng.IntN(3) != 0 {
				f.dense[i] = special[rng.IntN(len(special))]
			}
		}
		p, err := denseProblem(f.left, f.right, f.dense)
		if err != nil {
			t.Fatal(err)
		}
		var c cost
		got := weightedModes(p.rows, p.right, shift, &c)
		for i := range m {
			h := make(map[int64]uint64)
			for j := range n {
				h[f.dense[i*n+j]-shift[j]] += f.right[j]
			}
			var high uint64
			var want int64
			for v, k := range h {
				if k > high || k == high && v < want {
					high, want = k, v
				}
			}
			if got[i] != want {
				t.Fatal(trial, i, got[i], want)
			}
		}
		if c.updates != uint64(n+4*p.nnz) || c.terms != uint64(4*p.nnz) || c.ring != uint64(n+p.nnz) {
			t.Fatal(c)
		}
		checkCandidate(t, f, p, p.solve())
		z := result{u: got, v: shift}
		p.score(&z)
		checkCandidate(t, f, p, z)
	}
}

func TestOffsetsAllBinaryTables(t *testing.T) {
	for mask := range 512 {
		z := make([]int64, 9)
		for k := range z {
			z[k] = int64((mask >> k) & 1)
		}
		for _, weights := range [][2][]uint64{
			{ones(3), ones(3)},
			{[]uint64{1, 3, 1}, []uint64{2, 1, 2}},
		} {
			l, r := weights[0], weights[1]
			p, err := denseProblem(l, r, z)
			if err != nil {
				t.Fatal(err)
			}
			best, unique := exact3(z, l, r)
			for _, method := range methods {
				x := p.candidate(method)
				cert := x.certificate(p.total)
				if x.weight < best || cert != "open" && x.weight != best || cert == "unique" && !unique {
					t.Fatal(mask, weights, x, best, unique)
				}
			}
		}
	}
}

func TestOffsetsLargeSparseInput(t *testing.T) {
	l, r := ones(1300), ones(1700)
	p, err := sparseProblem(l, r, []entry{{1299, 1699, -1 << 63}})
	if err != nil {
		t.Fatal(err)
	}
	res := p.solve()
	if res.weight != 1 || res.work.keys > 30*uint64(len(l)+len(r)+1) || p.prep.reads != 1 {
		t.Fatal(res.weight, res.work, p.prep)
	}
	count := 0
	p.emit(res, func(e entry) {
		if e != (entry{1299, 1699, -1 << 63}) {
			t.Fatal(e)
		}
		count++
	})
	if count != 1 {
		t.Fatal(count)
	}
}

func TestOffsetsInvalid(t *testing.T) {
	if _, err := denseProblem(nil, nil, nil); err != errInput {
		t.Fatal(err)
	}
	if _, err := denseProblem(ones(2), ones(3), []int64{1, 2}); err != errInput {
		t.Fatal(err)
	}
	for _, w := range [][]uint64{{0}, {^uint64(0), 1}, {1 << 62}} {
		if _, err := sparseProblem(w, ones(2), nil); err != errInput {
			t.Fatal(w, err)
		}
	}
	for _, z := range [][]entry{{{0, 0, 0}}, {{0, 0, 1}, {0, 0, -1}}, {{-1, 0, 1}}, {{1, 2, 1}}} {
		if _, err := sparseProblem(ones(2), ones(2), z); err != errInput {
			t.Fatal(z, err)
		}
	}
}

func TestOffsetsCSV(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf, 8, false); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 1+12*2*10 {
		t.Fatal(err, len(rows))
	}
}
