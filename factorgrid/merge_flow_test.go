package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func flowOracle(a, b []int64, m, d, width int) []int64 {
	y := make([]int64, m*width)
	for i := range m {
		for j := range width {
			var z uint64
			for k := range d {
				z += uint64(a[i*d+k]) * uint64(b[k*width+j])
			}
			y[i*width+j] = int64(z)
		}
	}
	return y
}

func flowTestPlan(t *testing.T, a []int64, m, d int, mode MergeMode) *MergeFlow {
	t.Helper()
	data := slices.Clone(a)
	p, err := CompileMergeFlow(data, m, d, mode)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	if p.Rows() != m || p.Cols() != d || p.RetainedBytes() == 0 {
		t.Fatal("plan metadata")
	}
	return p
}

func flowTestWorker(t *testing.T, p *MergeFlow, w *MergeFlowWorker, b, want []int64, width int) {
	t.Helper()
	l := p.Layout()
	var dense, guarded, immediate MergeFlowStats
	for _, mode := range []MergeFlowMode{FlowGuarded, FlowDense, FlowDeferred, FlowCredit, FlowImmediate, FlowPositive, FlowReady, FlowGuarded} {
		out := make([]int64, len(want))
		for k := range out {
			out[k] = 13
		}
		x := b
		if len(b) == len(want) && mode != FlowDeferred {
			copy(out, b)
			x = out
		}
		s, err := w.Mul(out, x, width, mode)
		if err != nil || !slices.Equal(want, out) {
			t.Fatalf("m=%d d=%d width=%d mode=%d got %v want %v err %v", p.m, p.d, width, mode, out, want, err)
		}
		if s.Inputs != uint64(len(b)) || s.Outputs != uint64(len(out)) ||
			s.Edges != s.Pairs+s.Adds || s.Cancelled > s.Adds || s.Repairs > s.Negations {
			t.Fatal("inconsistent work counts", s)
		}
		for _, v := range w.val {
			if v != 0 {
				t.Fatal("uncleared value")
			}
		}
		for _, v := range w.head {
			if v != 0 {
				t.Fatal("uncleared bucket")
			}
		}
		switch mode {
		case FlowDense:
			dense = s
			if s.Adds != uint64(l.Pairs*width) || s.Products != uint64(l.Products*width) || s.Negations != uint64(l.Negations*width) {
				t.Fatal("static counts", l, s)
			}
		case FlowGuarded:
			if guarded.Inputs > 0 && s != guarded {
				t.Fatal("non-repeatable", s, guarded)
			}
			guarded = s
		case FlowCredit:
			if s.Adds+s.Negations > dense.Adds+dense.Negations || s.Products != guarded.Products || s.Edges != guarded.Edges || s.Repairs > guarded.Repairs {
				t.Fatal("early release", s, dense, guarded)
			}
		case FlowImmediate:
			immediate = s
			if s.Adds+s.Negations > dense.Adds+dense.Negations {
				t.Fatal(s, dense)
			}
		case FlowPositive, FlowReady:
			if s.Negations > immediate.Negations || s.Probes > s.Edges ||
				s.Adds != guarded.Adds || s.Products != guarded.Products || s.Edges != guarded.Edges || s.Cancelled != guarded.Cancelled {
				t.Fatal("positive edge guard", mode, s, immediate)
			}
		case FlowDeferred:
			if s.Repairs != 0 || s.Adds != guarded.Adds || s.Products != guarded.Products || s.Edges != guarded.Edges ||
				s.Cancelled != guarded.Cancelled {
				t.Fatal("guard altered support", s, guarded)
			}
		}
	}
	if guarded.Adds+guarded.Negations > dense.Adds+dense.Negations || guarded.Products > dense.Products ||
		guarded.Leaves > dense.Leaves || guarded.Edges > dense.Edges {
		t.Fatal("arithmetic or event bound", guarded, dense)
	}
}

func TestMergeFlowGuard(t *testing.T) {
	// Both outputs consume the same negative singleton as their left
	// operand. Deferral alone loses one arithmetic operation.
	p := flowTestPlan(t, []int64{1, -1, -1, 0, 1, -1, 0, -1}, 2, 4, MergeBalanced)
	if h := p.Layout(); h.Guards != 1 || h.Pairs != 3 || h.Negations != 0 {
		t.Fatal(h)
	}
	w := p.NewWorker()
	for _, mode := range []MergeFlowMode{FlowGuarded, FlowDeferred, FlowDense} {
		y := make([]int64, 2)
		s, e := w.Mul(y, []int64{0, 7, 2, 3}, 1, mode)
		if e != nil || !slices.Equal(y, []int64{-9, -10}) {
			t.Fatal(y, s, e)
		}
		if s.Operations() != []uint64{3, 4, 3}[mode] || s.Repairs != []uint64{1, 0, 0}[mode] {
			t.Fatal(s)
		}
	}
	y := []int64{2, 3}
	s, e := w.Mul(y, make([]int64, 4), 1, FlowGuarded)
	if e != nil || s != (MergeFlowStats{Inputs: 4, Outputs: 2}) || y[0] != 0 || y[1] != 0 {
		t.Fatal(s, y, e)
	}
}

func TestMergeFlowSigned(t *testing.T) {
	const z int64 = -1 << 63
	a := []int64{z, 1, z, 0, z, -1, z, 0, 0, z, 0, z, 0, z, 0, z, 0, 0, 0, 0}
	b := []int64{1, 2, z, z, 0, 2, z, z, 1, z, 3, 1}
	for _, shape := range []MergeMode{MergeBalanced, MergePrefix} {
		p := flowTestPlan(t, a, 5, 4, shape)
		h := p.Layout()
		if h.Outputs != 2 || h.Negations != 1 || h.Leaves != 5 {
			t.Fatal(h)
		}
		flowTestWorker(t, p, p.NewWorker(), b, flowOracle(a, b, 5, 4, 3), 3)
	}
}

func TestMergeFlowExhaustive(t *testing.T) {
	// Each column independently, not just the sum over many columns.
	for _, shape := range []MergeMode{MergeBalanced, MergePrefix} {
		for code := range 729 {
			a := make([]int64, 6)
			for i, x := 0, code; i < len(a); i, x = i+1, x/3 {
				a[i] = int64(x%3 - 1)
			}
			p := flowTestPlan(t, a, 2, 3, shape)
			w := p.NewWorker()
			for q := range 27 {
				b := []int64{int64(q%3 - 1), int64(q/3%3 - 1), int64(q/9 - 1)}
				flowTestWorker(t, p, w, b, flowOracle(a, b, 2, 3, 1), 1)
			}
		}
	}
}

func TestMergeFlowSparse(t *testing.T) {
	r := rand.New(rand.NewPCG(2984, 98))
	vals := []int64{0, 0, 0, 1, 1, -1, 2, -2, 17, -17, -1 << 63, 1<<63 - 1, 1 << 62}
	pick := func() int64 {
		if r.IntN(11) == 0 {
			return int64(r.Uint64())
		}
		return vals[r.IntN(len(vals))]
	}
	for repeat := range 400 {
		m, d := r.IntN(23)+1, r.IntN(21)+1
		a := make([]int64, m*d)
		var terms []MergeTerm
		for i := range a {
			a[i] = pick()
			if i >= d && r.IntN(3) == 0 {
				a[i] = -a[i-d]
			}
			if a[i] != 0 {
				terms = append(terms, MergeTerm{i / d, i % d, a[i]})
			}
		}
		r.Shuffle(len(terms), func(i, j int) { terms[i], terms[j] = terms[j], terms[i] })
		for _, shape := range []MergeMode{MergeBalanced, MergePrefix} {
			p := flowTestPlan(t, a, m, d, shape)
			q, err := CompileMergeFlowSparse(terms, m, d, shape)
			if err != nil || p.Layout() != q.Layout() {
				t.Fatalf("repeat %d: sparse layout %v", repeat, err)
			}
			w, v := p.NewWorker(), q.NewWorker()
			for _, width := range []int{1, 7, 2, 1} {
				b := make([]int64, d*width)
				for i := range b {
					b[i] = pick()
				}
				want := flowOracle(a, b, m, d, width)
				flowTestWorker(t, p, w, b, want, width)
				flowTestWorker(t, q, v, b, want, width)
			}
		}
	}
}

func TestMergeFlowLimits(t *testing.T) {
	if _, e := CompileMergeFlow([]int64{1}, 1, 2, MergePrefix); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := CompileMergeFlow(nil, 0, 1, MergeBalanced); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := CompileMergeFlowSparse(nil, 1, 2, MergeIntervals); e != ErrShape {
		t.Fatal(e)
	}
	for _, terms := range [][]MergeTerm{{{0, 1, 0}}, {{0, 1, 1}, {0, 1, 2}}, {{1, 0, -1}}} {
		if _, e := CompileMergeFlowSparse(terms, 1, 2, MergeBalanced); e != ErrShape {
			t.Fatal(e)
		}
	}
	p := flowTestPlan(t, []int64{1, -1}, 1, 2, MergeBalanced)
	w := p.NewWorker()
	if w.RetainedBytes() == 0 {
		t.Fatal("worker")
	}
	x := []int64{3, 4}
	y := []int64{17}
	for _, c := range []struct {
		y, x  []int64
		width int
		mode  MergeFlowMode
	}{
		{y, x, 0, FlowDense}, {y, x, 1, 20}, {x[:1], x, 1, FlowGuarded}, {nil, x, 1, FlowDense}, {y, x[:1], 1, FlowDeferred},
	} {
		if s, e := w.Mul(c.y, c.x, c.width, c.mode); e != ErrShape || s != (MergeFlowStats{}) || y[0] != 17 || x[0] != 3 {
			t.Fatal(c, e, s)
		}
	}
	for _, mode := range []MergeFlowMode{FlowGuarded, FlowDeferred, FlowDense, FlowCredit, FlowImmediate, FlowPositive, FlowReady} {
		n := testing.AllocsPerRun(30, func() {
			if _, e := w.Mul(y, x, 1, mode); e != nil {
				panic(e)
			}
		})
		if n != 0 || y[0] != -1 {
			t.Fatal(n, y)
		}
	}
}

// The left half groups x2-x3, arriving as the right term of
// j*x0+(x2-x3). The other subtree subtracts j*x4.
// Positive-edge guards help when x0 is zero. A known positive
// contribution exempts the recipients of the second input.
func TestMergeFlowReady(t *testing.T) {
	const q = 5
	var a []int64
	for j := int64(1); j <= q; j++ {
		a = append(a, j, 0, 1, -1, -j, 0, 0, 0)
	}
	p := flowTestPlan(t, a, q, 8, MergeBalanced)
	w := p.NewWorker()
	if l := p.Layout(); l.Guards != 0 || l.PositiveGuards != 1 {
		t.Fatal(l)
	}
	for _, first := range []int64{0, 2} {
		x := []int64{first, 0, 0, 1, 1, 0, 0, 0}
		want := flowOracle(a, x, q, 8, 1)
		flowTestWorker(t, p, w, x, want, 1)
		for _, mode := range []MergeFlowMode{FlowGuarded, FlowImmediate, FlowPositive, FlowReady} {
			got := make([]int64, q)
			s, e := w.Mul(got, x, 1, mode)
			n := uint64(1)
			if mode == FlowGuarded {
				n = q
			}
			if first != 0 && (mode == FlowGuarded || mode == FlowReady) {
				n = 0
			}
			if e != nil || s.Negations != n || !slices.Equal(got, want) {
				t.Fatal(first, mode, n, s, got, want, e)
			}
		}
	}
}
