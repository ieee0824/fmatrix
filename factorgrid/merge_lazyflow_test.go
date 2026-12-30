package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func lazyFlowPlan(t *testing.T, a []int64, m, d int, shape MergeMode) *MergeFlow {
	t.Helper()
	p, err := CompileMergeFlow(a, m, d, shape)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func lazyFlowCheck(t *testing.T, p *MergeFlow, w *MergeLazyFlowWorker, ref *MergeFlowWorker, a, x []int64, width int) {
	t.Helper()
	want := make([]int64, p.m*width)
	for i := range p.m {
		for k := range p.d {
			for j := range width {
				q := i*width + j
				want[q] = int64(uint64(want[q]) + uint64(a[i*p.d+k])*uint64(x[k*width+j]))
			}
		}
	}
	ordinary := make([]int64, len(want))
	y := make([]int64, len(want))
	for _, mode := range [...]MergeFlowMode{FlowReady, FlowGuarded, FlowDeferred, FlowImmediate, FlowDense, FlowCredit, FlowPositive, FlowReady} {
		g, err := ref.Mul(ordinary, x, width, mode)
		if err != nil || !slices.Equal(ordinary, want) {
			t.Fatalf("reference mode %d: %v expected %v err %v", mode, ordinary, want, err)
		}
		b := x
		if p.m == p.d {
			copy(y, x)
			b = y
		} else {
			for k := range y {
				y[k] = 13
			}
		}
		s, err := w.Mul(y, b, width, mode)
		if err != nil || !slices.Equal(y, want) || s.Reference() != g {
			t.Fatalf("mode %d matrix %v input %v got %v want %v err %v stats %+v reference %+v", mode, a, x, y, want, err, s, g)
		}
		if s.Products != g.Products || s.Adds+s.Reused != g.Adds || s.Negations > g.Negations+s.Reused ||
			s.Repairs > g.Repairs+s.Reused || s.Repairs > s.Negations || s.Operations() > g.Operations() ||
			s.Edges != s.Pairs+s.Adds+s.Reused || s.Cancelled > s.Adds+s.Reused {
			t.Fatalf("arithmetic mode %d stats %+v reference %+v", mode, s, g)
		}
		if w.cache == nil && s.Reused != 0 {
			t.Fatal("unexpected memo hit")
		}
		for _, v := range w.ref {
			if v != 0 {
				t.Fatal("stale reference")
			}
		}
		for _, v := range w.head {
			if v != 0 {
				t.Fatal("stale queue")
			}
		}
	}
}

func TestMergeLazyFlowAlias(t *testing.T) {
	p := lazyFlowPlan(t, []int64{1, 0, -1, 0, 1, -1}, 2, 3, MergePrefix)
	w := p.NewLazyWorker()
	for _, v := range []int64{7, -1 << 63, 0, -3, 0, 7} {
		y := []int64{11, 12}
		s, err := w.Mul(y, []int64{0, 0, v}, 1, FlowReady)
		if err != nil || y[0] != -v || y[1] != -v || s.Adds != 0 {
			t.Fatal(v, s, y, err)
		}
		var virtual, actual uint64
		if v != 0 {
			virtual = 2
		}
		if v != 0 && v != -1<<63 {
			actual = 1
		}
		if s.Negations != actual || s.VirtualNegations != virtual || s.Repairs != 0 {
			t.Fatal(v, s)
		}
	}
}

func TestMergeLazyFlowReservation(t *testing.T) {
	for _, sign := range []int64{1, -1} {
		a := []int64{1, -1, sign, 0, 1, -1, 0, sign}
		p := lazyFlowPlan(t, a, 2, 4, MergeBalanced)
		w := p.NewLazyWorker()
		b := []int64{0, 7, 2, 3}
		lazyFlowCheck(t, p, w, p.NewWorker(), a, b, 1)
		for _, mode := range []MergeFlowMode{FlowGuarded, FlowImmediate, FlowPositive} {
			y := make([]int64, 2)
			s, err := w.Mul(y, b, 1, mode)
			var paid uint64
			if sign < 0 {
				paid = 1
			}
			if err != nil || y[0] != -7+sign*2 || y[1] != -7+sign*3 ||
				s.VirtualRepairs != 1 || s.Repairs != paid || s.Adds != 2 || s.Negations != paid {
				t.Fatal(sign, mode, y, s, err)
			}
		}
	}
}

func TestMergeLazyFlowExhaustive(t *testing.T) {
	// All ternary 2-by-3 matrices and each ternary input separately.
	for _, shape := range []MergeMode{MergeBalanced, MergePrefix} {
		for code := range 729 {
			a := make([]int64, 6)
			for i, x := 0, code; i < len(a); i, x = i+1, x/3 {
				a[i] = int64(x%3) - 1
			}
			p := lazyFlowPlan(t, a, 2, 3, shape)
			w, ref := p.NewLazyWorker(), p.NewWorker()
			for q := range 27 {
				x := []int64{int64(q%3) - 1, int64(q/3%3) - 1, int64(q/9) - 1}
				lazyFlowCheck(t, p, w, ref, a, x, 1)
			}
		}
	}
}

func lazyFlowRandom(t *testing.T, newWorker func(*MergeFlow) *MergeLazyFlowWorker) {
	t.Helper()
	r := rand.New(rand.NewPCG(173, 897))
	values := []int64{0, 0, 0, 0, 1, -1, 1, -1, 2, -2, 3, -3, -1 << 63, 1<<63 - 1, 1 << 62}
	pick := func() int64 {
		if r.IntN(11) == 0 {
			return int64(r.Uint64())
		}
		return values[r.IntN(len(values))]
	}
	for repeat := range 180 {
		m, d := 1+r.IntN(14), 1+r.IntN(15)
		if repeat%4 == 0 {
			m = d
		}
		a := make([]int64, m*d)
		for i := range a {
			a[i] = pick()
			if i >= d && r.IntN(4) == 0 {
				a[i] = -a[i-d]
			}
		}
		for _, shape := range []MergeMode{MergeBalanced, MergePrefix} {
			p := lazyFlowPlan(t, a, m, d, shape)
			w, ref := newWorker(p), p.NewWorker()
			for _, width := range []int{1, 4, 7, 1} {
				x := make([]int64, d*width)
				for i := range x {
					x[i] = pick()
				}
				lazyFlowCheck(t, p, w, ref, a, x, width)
			}
		}
	}
}

func TestMergeLazyFlowRandom(t *testing.T) {
	lazyFlowRandom(t, (*MergeFlow).NewLazyWorker)
}

func TestMergeLazyFlowLimits(t *testing.T) {
	if (*MergeFlow)(nil).NewLazyWorker() != nil {
		t.Fatal("nil plan")
	}
	p := lazyFlowPlan(t, []int64{1, -1}, 1, 2, MergeBalanced)
	w := p.NewLazyWorker()
	if w.RetainedBytes() == 0 {
		t.Fatal("empty worker")
	}
	y, x := []int64{11}, []int64{3, 4}
	for _, test := range []struct {
		y, x  []int64
		width int
		mode  MergeFlowMode
	}{
		{y, x, 0, FlowPositive}, {y, x, 1, 255}, {y, x[:1], 1, FlowGuarded},
		{nil, x, 1, FlowDense}, {x[:1], x, 1, FlowReady},
	} {
		s, err := w.Mul(test.y, test.x, test.width, test.mode)
		if err != ErrShape || s != (MergeLazyFlowStats{}) || y[0] != 11 || x[0] != 3 {
			t.Fatal(test, s, err)
		}
	}
	for _, mode := range []MergeFlowMode{FlowReady, FlowGuarded, FlowDense, FlowPositive, FlowCredit} {
		n := testing.AllocsPerRun(30, func() {
			if _, err := w.Mul(y, x, 1, mode); err != nil {
				panic(err)
			}
		})
		if n != 0 || y[0] != -1 {
			t.Fatal(n, y)
		}
	}
}
