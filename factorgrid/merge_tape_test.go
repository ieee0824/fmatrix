package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkTape(t *testing.T, a []int64, m, n int, p *MergeTree, rng *rand.Rand) {
	t.Helper()
	v := p.program
	active := 0
	for _, x := range v.out {
		if x != 0 {
			active++
		}
	}
	previous := 0
	for mode := MergeBinaryTape; mode <= MergeTrimTape; mode++ {
		q, err := p.Tape(mode)
		if err != nil {
			t.Fatal(err)
		}
		z := q.Layout()
		stats, ts := q.Stats(), q.TransposeStats()
		if q.Rows() != m || q.Cols() != n || stats.CoreRows != m || stats.CoreCols != n ||
			z.Mode != mode || q.WorkLen() != 1+len(v.in)+z.Named+v.mult ||
			q.WorkLenFor(3) != q.WorkLen() || q.WorkLenFor(4) != 4*q.WorkLen() ||
			stats.Additions != p.Stats().Additions+z.Extra || ts.Additions != p.TransposeStats().Additions+z.Extra ||
			stats.Multiplies != v.mult || ts.Multiplies != v.mult || stats.Coefficients != len(v.constants) ||
			stats.IndexBytes != ts.IndexBytes || q.RetainedBytes() <= uint64(stats.IndexBytes+8*stats.Coefficients) {
			t.Fatal("stats", m, n, mode, z, stats, ts)
		}
		if mode == MergeBinaryTape {
			if z.Named != v.adds || z.References != 2*v.adds+len(v.out) || z.Headers != 0 {
				t.Fatal("binary", z)
			}
		} else {
			if z.References != v.adds+z.Extra+z.Named+active || z.Headers != z.Named+len(v.out) ||
				z.Extra > z.Upper || z.Upper > z.Candidates || 3*z.Extra < 2*z.Upper {
				t.Fatal("variable arity", z)
			}
			if mode == MergeTrimTape && z.References+z.Headers+z.Extra != previous {
				t.Fatal("saving", z, previous)
			}
		}
		previous = z.References + z.Headers
		checkArithmetic(t, a, m, n, rng, q)
		checkTapePanel(t, a, m, n, q, rng)
	}
}

func checkTapePanel(t *testing.T, a []int64, m, n int, q *MergeTape, rng *rand.Rand) {
	t.Helper()
	for _, tr := range []bool{false, true} {
		h, w, eval := m, n, q.Mul
		if tr {
			h, w, eval = n, m, q.MulTranspose
		}
		for _, k := range []int{4, 9, 11} {
			b, out := make([]int64, w*k), make([]int64, h*k)
			scratch := make([]int64, q.WorkLenFor(k))
			for i := range b {
				b[i] = int64(rng.Uint64())
			}
			for i := range scratch {
				scratch[i] = int64(rng.Uint64())
			}
			expected := reference(a, b, m, n, k, tr)
			if eval(out, b, k, scratch) != nil || !slices.Equal(out, expected) {
				t.Fatal("panel", k, m, n, q.Layout(), tr)
			}
			if m == n && (eval(b, b, k, scratch) != nil || !slices.Equal(b, expected)) {
				t.Fatal("panel alias", m, n, k, tr)
			}
		}
	}
}

func TestMergeTape(t *testing.T) {
	rng := rand.New(rand.NewPCG(274, 9112))
	for i := range 180 {
		m, n := 1+rng.IntN(21), 1+rng.IntN(18)
		if i%3 == 0 {
			m = n
		}
		a := make([]int64, m*n)
		for j := range a {
			switch i % 7 {
			case 0:
			case 1:
				a[j] = 1
			case 2:
				a[j] = int64(rng.Uint64())
			case 3:
				a[j] = []int64{math.MinInt64, -1, math.MaxInt64, 0, 1, 0}[rng.IntN(6)]
			default:
				a[j] = int64(rng.IntN(2))
			}
		}
		for _, tr := range []bool{false, true} {
			mode := []MergeMode{MergeBalanced, MergePrefix, MergeIntervals, MergeWaves, MergeGreedy, MergeGuarded}[i%6]
			p, err := CompileMerge(a, m, n, MergeOptions{Mode: mode, ByRows: tr})
			if err != nil {
				t.Fatal(err)
			}
			checkTape(t, a, m, n, p, rng)
		}
	}
}

func TestMergeTapeLimits(t *testing.T) {
	var p *MergeTree
	if _, err := p.Tape(MergeBinaryTape); err != ErrShape {
		t.Fatal("nil")
	}
	if _, err := new(MergeTree).Tape(0); err != ErrShape {
		t.Fatal("empty")
	}
	if new(MergeTape).Mul(nil, nil, 1, nil) != ErrShape {
		t.Fatal("invalid operands")
	}
	for _, n := range []int{65535, 65536} {
		a := make([]int64, n)
		a[n-1] = 1
		p, e := CompileMergeSparse([]MergeTerm{{Row: 0, Col: n - 1, Value: 1}}, 1, n, MergeOptions{Mode: MergeGuarded})
		if e != nil {
			t.Fatal(e)
		}
		q, e := p.Tape(MergeFoldTape)
		if e != nil || (q.layout.IndexBits == 16) != (n == 65535) {
			t.Fatal(n, e)
		}
		checkTape(t, a, 1, n, p, rand.New(rand.NewPCG(17, 91)))
		if _, e := p.Tape(99); e != ErrShape {
			t.Fatal("mode")
		}
	}
}

func TestMergeTapeOwnership(t *testing.T) {
	a := []int64{7, -1, 17, 7, 1, 17, 0, -1, 17}
	p, e := CompileMerge(a, 3, 3, MergeOptions{})
	if e != nil {
		t.Fatal(e)
	}
	q, e := p.Tape(MergeTrimTape)
	if e != nil {
		t.Fatal(e)
	}
	clear(p.program.constants)
	clear(p.program.code)
	clear(p.program.in)
	clear(p.program.out)
	checkArithmetic(t, a, 3, 3, rand.New(rand.NewPCG(15, 401)), q)
	b, y, w := make([]int64, 12), make([]int64, 12), make([]int64, q.WorkLenFor(4))
	if n := testing.AllocsPerRun(20, func() {
		if q.Mul(y, b, 4, w) != nil || q.MulTranspose(b, y, 4, w) != nil {
			panic("product")
		}
	}); n != 0 {
		t.Fatal("allocations", n)
	}
}
