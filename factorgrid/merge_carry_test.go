package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkCarry(t *testing.T, a []int64, m, n int, p *MergeCarry, g *rand.Rand) {
	t.Helper()
	z := p.Layout()
	s := p.Stats()
	if z.References > z.Reads || z.Reads > z.Original || z.SkippedStores > z.Named ||
		p.Rows() != m || p.Cols() != n || p.WorkLenFor(3) != p.WorkLen() || p.WorkLenFor(4) != 4*p.WorkLen() ||
		p.RetainedBytes() <= uint64(s.IndexBytes+8*s.Coefficients) {
		t.Fatal("layout", z, s)
	}
	if !z.Fallback {
		want := z.IndexBits/8*z.References + 8*(z.Runs+s.Multiplies+(s.Multiplies+z.Reads+63)/64)
		if s.IndexBytes != want {
			t.Fatal("bytes", s, want, z)
		}
	}
	checkArithmetic(t, a, m, n, g, p)
	for _, tr := range []bool{false, true} {
		h, d, apply := m, n, p.Mul
		if tr {
			h, d, apply = n, m, p.MulTranspose
		}
		for _, width := range []int{4, 9, 11} {
			x := make([]int64, d*width)
			y := make([]int64, h*width)
			w := make([]int64, p.WorkLenFor(width))
			for i := range x {
				x[i] = int64(g.Uint64())
			}
			for i := range w {
				w[i] = int64(g.Uint64())
			}
			want := reference(a, x, m, n, width, tr)
			if apply(y, x, width, w) != nil || !slices.Equal(y, want) {
				t.Fatal("carry panel", z, width, m, n, tr)
			}
			if m == n && (apply(x, x, width, w) != nil || !slices.Equal(x, want)) {
				t.Fatal("aliased panel", z, width)
			}
		}
	}
}

func TestMergeCarryArithmetic(t *testing.T) {
	g := rand.New(rand.NewPCG(197, 37))
	for i := range 100 {
		m, n := 1+g.IntN(17), 1+g.IntN(16)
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
				a[j] = int64(g.Uint64())
			case 3:
				a[j] = []int64{math.MinInt64, math.MaxInt64, -1, 0, 1, 0}[g.IntN(6)]
			default:
				a[j] = int64(g.IntN(2))
			}
		}
		for _, tr := range []bool{false, true} {
			mode := []MergeMode{MergeBalanced, MergePrefix, MergeIntervals, MergeGuarded}[i%4]
			tree, err := CompileMerge(a, m, n, MergeOptions{Mode: mode, ByRows: tr})
			if err != nil {
				t.Fatal(err)
			}
			p, err := tree.Carry()
			if err != nil {
				t.Fatal(err)
			}
			if p.Stats().Additions != tree.Stats().Additions ||
				p.TransposeStats().Additions != tree.TransposeStats().Additions ||
				p.Stats().Multiplies != tree.Stats().Multiplies {
				t.Fatal(p.Layout())
			}
			checkCarry(t, a, m, n, p, g)
			for _, base := range []MergeTapeMode{MergeRunTape, MergeFoldTape} {
				q, err := tree.Tape(base)
				if err != nil {
					t.Fatal(err)
				}
				if p.Stats().IndexBytes > q.Stats().IndexBytes {
					t.Fatal("missed fallback", p.Layout(), q.Layout())
				}
				// Exercise both candidates even on short rows for which
				// the public entry point retains a baseline tape.
				c := compileCarry(q, q.short)
				checkCarry(t, a, m, n, c, g)
			}
		}
	}
}

// Reconstruct the linear map directly from a set of SSA lists. The
// direct product does not depend on the carry planner or decoder.
func carryFixture(t *testing.T, form carryForm, k int, wide bool) {
	t.Helper()
	const n, d = 15, 256
	step := form.step()
	kind := form.shape()
	chain := kind == carryOnly || kind == carryChain
	named := 0
	if chain {
		named = n
	}
	zig := func(j int) int {
		if j%2 == 0 {
			return j + 1
		}
		return 51 - j
	}
	var lists [][]int
	for i := range n {
		j := i
		if step < 0 {
			j = n - 1 - i
		}
		var v []int
		if step == 0 {
			switch kind {
			case carryPlain:
				v = []int{zig(2 * i), zig(2*i + 1)}
			case carryWalk:
				v = []int{zig(i), zig(i + 1)}
			default:
				v = []int{251, zig(i)}
			}
		} else {
			switch kind {
			case carryPlain:
				v = []int{1 + j, 35 + j}
			case carryWalk:
				v = []int{1 + j, 2 + j}
			default:
				v = []int{251, 1 + j}
			}
		}
		if i > 0 && chain {
			v[0] = d + i
		}
		for len(v) < k {
			v = append(v, 60+20*len(v)+j)
		}
		if i%2 != 0 {
			slices.Reverse(v)
		}
		lists = append(lists, v)
	}
	if kind == carryOnly {
		lists = append(lists, []int{d + n})
	}
	if kind == carryChain {
		for i := range n {
			lists = append(lists, []int{d + i + 1})
		}
	}
	w := make([][]int64, d+1+named)
	for i := 1; i <= d; i++ {
		w[i] = make([]int64, d)
		w[i][i-1] = 1
	}
	p := &MergeTape{inputs: d, outputs: len(lists) - named}
	p.layout = MergeTapeLayout{Mode: MergeFoldTape, Named: named, IndexBits: 16}
	var a []int64
	for i, r := range lists {
		v := make([]int64, d)
		for _, x := range r {
			for j, y := range w[x] {
				v[j] += y
			}
			p.short.refs = append(p.short.refs, uint16(x))
			p.long.refs = append(p.long.refs, uint32(x))
		}
		if i < named {
			w[d+i+1] = v
		} else {
			a = append(a, v...)
		}
		p.short.lengths = append(p.short.lengths, uint16(len(r)))
		p.long.lengths = append(p.long.lengths, uint32(len(r)))
		p.adds += len(r) - 1
	}
	var q *MergeCarry
	if wide {
		p.layout.IndexBits = 32
		q = compileCarry(p, p.long)
	} else {
		q = compileCarry(p, p.short)
	}
	if r := q.runs[0]; r.form() != form || r.count() != n ||
		(form.shape() == carryOnly && q.Layout().SkippedStores != n-1) {
		t.Fatal("uncovered mode", k, wide, form, r.form(), r.count(), q.Layout())
	}
	checkCarry(t, a, p.outputs, d, q, rand.New(rand.NewPCG(uint64(form), uint64(k))))
}

func TestMergeCarryForms(t *testing.T) {
	for f := carryPlain; f < carryForms; f++ {
		for _, k := range []int{2, 3, 5} {
			carryFixture(t, f, k, k == 3)
		}
	}
}

func TestMergeCarryBoundary(t *testing.T) {
	var p *MergeTree
	if _, err := p.Carry(); err != ErrShape {
		t.Fatal("nil tree")
	}
	if _, err := new(MergeTree).Carry(); err != ErrShape {
		t.Fatal("empty tree")
	}
	if err := new(MergeCarry).Mul(nil, nil, 1, nil); err != ErrShape {
		t.Fatal("invalid carry")
	}
	for _, d := range []int{65535, 65536} {
		var terms []MergeTerm
		for i := range 24 {
			terms = append(terms, MergeTerm{i, d - 1 - i, 1}, MergeTerm{i, d - 2 - i, 1})
		}
		tree, err := CompileMergeSparse(terms, 24, d, MergeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		q, err := tree.Carry()
		if err != nil || q.Layout().Fallback || q.Layout().Walk != 24 ||
			q.Layout().Strided != 24 || q.Layout().References != 2 ||
			(q.Layout().IndexBits == 16) != (d == 65535) {
			t.Fatal(d, err, q.Layout())
		}
		x := make([]int64, d)
		for i := range x {
			x[i] = int64(i)
		}
		y := make([]int64, 24)
		w := make([]int64, q.WorkLen())
		if q.Mul(y, x, 1, w) != nil || q.Mul(x[:24], x, 1, w) != ErrShape {
			t.Fatal("apply")
		}
		for i, v := range y {
			if v != int64(2*d-3-2*i) {
				t.Fatal(d, i, v)
			}
		}
		if q.MulTranspose(x, y, 1, w) != nil {
			t.Fatal("reverse")
		}
		for i, v := range x {
			var want int64
			for _, j := range []int{d - 1 - i, d - 2 - i} {
				if j >= 0 && j < len(y) {
					want += y[j]
				}
			}
			if v != want {
				t.Fatal("transpose", d, i, v, want)
			}
		}
	}
}
