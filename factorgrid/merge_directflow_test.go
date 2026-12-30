package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Compute a fresh signed expression from the entire spatial tree of
// every row. This test oracle does not use the static flow or its IDs.
// Coefficients here exclude MinInt64, whose self-negative convention is
// tested separately against the actual flow.
func directFlowKeys(a, x []int64, m, d int, shape MergeMode) uint64 {
	type leaf struct {
		col  int
		coef int64
	}
	leaves := make(map[leaf]int)
	pairs := make(map[[2]int]int)
	id := 0
	var visit func([]int64, int, int) (int, int64)
	visit = func(row []int64, l, h int) (int, int64) {
		if h-l == 1 {
			c := row[l]
			v := x[l] * c
			if v == 0 {
				return 0, 0
			}
			if c < 0 {
				c = -c
			}
			k := leaf{l, c}
			if leaves[k] == 0 {
				id++
				leaves[k] = id
			}
			u := leaves[k]
			if row[l] < 0 {
				u = -u
			}
			return u, v
		}
		t := l + (h-l)/2
		if shape == MergePrefix {
			t = h - 1
		}
		u, p := visit(row, l, t)
		v, q := visit(row, t, h)
		if u == 0 {
			return v, q
		}
		if v == 0 {
			return u, p
		}
		sign := 1
		if u < 0 {
			u, v, sign = -u, -v, -1
		}
		k := [2]int{u, v}
		if pairs[k] == 0 {
			id++
			pairs[k] = id
		}
		if p+q == 0 {
			return 0, 0
		}
		return sign * pairs[k], p + q
	}
	for i := range m {
		visit(a[i*d:(i+1)*d], 0, d)
	}
	return uint64(len(pairs))
}

func directFlowCheck(t *testing.T, p *MergeDirectFlow, w *MergeDirectFlowWorker, a, x []int64, width int, shape MergeMode, checkKeys bool) {
	t.Helper()
	m, d := p.Rows(), p.Cols()
	ref := p.Flow().NewWorker()
	out, want := make([]int64, m*width), make([]int64, m*width)
	for i := range m {
		for k := range d {
			for j := range width {
				z := i*width + j
				want[z] = int64(uint64(want[z]) + uint64(a[i*d+k])*uint64(x[k*width+j]))
			}
		}
	}
	var keys uint64
	if checkKeys {
		col := make([]int64, d)
		for j := range width {
			for k := range d {
				col[k] = x[k*width+j]
			}
			keys += directFlowKeys(a, col, m, d, shape)
		}
	}
	for _, mode := range [...]MergeFlowMode{FlowPositive, FlowImmediate, FlowDeferred, FlowDense, FlowGuarded, FlowPositive} {
		g, err := ref.Mul(out, x, width, mode)
		if err != nil || !slices.Equal(out, want) {
			t.Fatal("reference", mode, out, want, err)
		}
		v := x
		if m == d {
			copy(out, x)
			v = out
		} else {
			for k := range out {
				out[k] = 11
			}
		}
		s, err := w.Mul(out, v, width, mode)
		if err != nil || !slices.Equal(out, want) || s.Reference() != g {
			t.Fatalf("shape %d mode %d A %v x %v got %v want %v err %v stats %+v reference %+v", shape, mode, a, x, out, want, err, s, g)
		}
		if checkKeys && mode != FlowDense && s.Adds != keys {
			t.Fatalf("shape %d mode %d A %v x %v keys %d adds %d", shape, mode, a, x, keys, s.Adds)
		}
		if s.Adds+s.Reused != g.Adds || s.Negations > g.Negations+s.Reused ||
			s.Repairs > g.Repairs+s.Reused || s.Operations() > g.Operations() ||
			s.Edges != s.Pairs+s.Adds+s.Reused || s.Cancelled > s.Adds+s.Reused {
			t.Fatalf("mode %d stats %+v reference %+v", mode, s, g)
		}
		if w.live != 0 {
			t.Fatal("live list")
		}
		for _, k := range w.base.head {
			if k != 0 {
				t.Fatal("pending depth")
			}
		}
		for i, b := range w.slots {
			if b != (directFlowSlot{}) || w.base.ref[i] != 0 || w.base.link[i] != 0 {
				t.Fatal("stale slot", i, b)
			}
		}
	}
}

func TestMergeDirectFlowLevels(t *testing.T) {
	// In each group of four leaves, a statically taller and a shorter
	// formula become the same pair. Grouping only by compressed height
	// misses these equalities and then also misses all their ancestors.
	for _, k := range [...]int{1, 2, 4, 8} {
		m, d := 1<<k, 4*k
		a, x := make([]int64, m*d), make([]int64, d)
		for j := range d {
			if j%2 == 0 {
				x[j] = int64(j + 1)
			}
		}
		for i := range m {
			for j := range k {
				a[i*d+4*j] = 1
				a[i*d+4*j+1] = int64((i >> j) & 1)
				a[i*d+4*j+2] = 1
			}
		}
		p, err := CompileMergeDirectFlow(a, m, d, MergeBalanced)
		if err != nil {
			t.Fatal(err)
		}
		w := p.NewWorker()
		directFlowCheck(t, p, w, a, x, 1, MergeBalanced, true)
		s, err := w.Mul(make([]int64, m), x, 1, FlowPositive)
		var expected uint64
		for n := 1; n <= k; n *= 2 {
			expected += uint64(k/n) << n
		}
		if err != nil || s.Adds != uint64(2*k-1) || s.Reference().Adds != expected || s.Negations != 0 {
			t.Fatal(k, s, expected, err)
		}
	}
}

func TestMergeDirectFlowCancellation(t *testing.T) {
	a := []int64{1, 1, 0, 1, 1, 0, 1, 1}
	p, err := CompileMergeDirectFlow(a, 2, 4, MergePrefix)
	if err != nil {
		t.Fatal(err)
	}
	w := p.NewWorker()
	for _, v := range []int64{3, -2, 1, -2, -1 << 63} {
		x := []int64{2, 0, 0, v}
		directFlowCheck(t, p, w, a, x, 1, MergePrefix, true)
		s, err := w.Mul(make([]int64, 2), x, 1, FlowPositive)
		var c uint64
		if v == -2 {
			c = 2
		}
		if err != nil || s.Adds != 1 || s.Reused != 1 || s.Cancelled != c {
			t.Fatal(v, s, err)
		}
	}
}

func TestMergeDirectFlowDirections(t *testing.T) {
	a := []int64{
		0, 0, 0, 0, 1, -1, -1, 0,
		0, 0, 0, 0, 0, 1, 1, 0,
		1, -1, 0, 0, 0, -1, 0, 0,
		0, 0, 1, -1, 0, -1, 0, 0,
		1, -1, 0, 0, 0, 0, 0, 1,
		0, 0, 1, -1, 0, 0, 0, 1,
		0, 0, 0, 0, 1, -1, 0, 1,
	}
	x := []int64{0, 2, 0, 5, 0, 3, 4, 7}
	p, err := CompileMergeDirectFlow(a, 7, 8, MergeBalanced)
	if err != nil {
		t.Fatal(err)
	}
	w := p.NewWorker()
	directFlowCheck(t, p, w, a, x, 1, MergeBalanced, true)
	s, err := w.Mul(make([]int64, 7), x, 1, FlowPositive)
	if err != nil || s.Reused != 1 || s.Adds != 6 || s.VirtualNegations != 3 {
		t.Fatal(s, err)
	}
	// This particular representative order skips the early purchase of
	// -x6 at v-x7. It wins against the ordinary reference (10), but
	// loses against the lazy-only schedule (8). Revisit the example if
	// the tie-breaking order of either worker changes.
	base, err := p.Flow().NewLazyWorker().Mul(make([]int64, 7), x, 1, FlowPositive)
	if err != nil || base.Operations() != 8 || s.Operations() != 9 || s.Reference().Operations() != 10 {
		t.Fatal(base, s, err)
	}
}

func TestMergeDirectFlowExhaustive(t *testing.T) {
	for _, shape := range [...]MergeMode{MergeBalanced, MergePrefix} {
		for code := range 729 {
			a := make([]int64, 6)
			for i, z := 0, code; i < len(a); i, z = i+1, z/3 {
				a[i] = int64(z%3) - 1
			}
			p, err := CompileMergeDirectFlow(a, 2, 3, shape)
			if err != nil {
				t.Fatal(err)
			}
			w := p.NewWorker()
			for q := range 27 {
				x := []int64{int64(q%3) - 1, int64(q/3%3) - 1, int64(q/9) - 1}
				directFlowCheck(t, p, w, a, x, 1, shape, true)
			}
		}
	}
}

func TestMergeDirectFlowSparse(t *testing.T) {
	r := rand.New(rand.NewPCG(4731, 93))
	v := []int64{0, 0, 0, 0, 1, 1, -1, -1, 2, -2, 3, -3, -1 << 63, 1<<63 - 1, 1 << 62}
	for repeat := range 240 {
		m, d := r.IntN(17)+1, r.IntN(19)+1
		if repeat%3 == 0 {
			m = d
		}
		a := make([]int64, m*d)
		var terms []MergeTerm
		checkKeys := repeat%2 == 0
		for i := range a {
			if checkKeys {
				a[i] = v[r.IntN(12)]
			} else {
				a[i] = v[r.IntN(len(v))]
			}
			if i >= d && r.IntN(5) == 0 {
				a[i] = -a[i-d]
			}
			if a[i] != 0 {
				terms = append(terms, MergeTerm{i / d, i % d, a[i]})
			}
		}
		r.Shuffle(len(terms), func(i, j int) { terms[i], terms[j] = terms[j], terms[i] })
		for _, shape := range [...]MergeMode{MergeBalanced, MergePrefix} {
			p, err := CompileMergeDirectFlowSparse(terms, m, d, shape)
			if err != nil {
				t.Fatal(err)
			}
			w := p.NewWorker()
			for _, width := range [...]int{1, 4, 1} {
				x := make([]int64, d*width)
				for i := range x {
					x[i] = v[r.IntN(len(v))]
					if r.IntN(12) == 0 {
						x[i] = int64(r.Uint64())
					}
				}
				directFlowCheck(t, p, w, a, x, width, shape, checkKeys)
			}
		}
	}
}

func TestMergeDirectFlowLimits(t *testing.T) {
	if (*MergeDirectFlow)(nil).NewWorker() != nil {
		t.Fatal("nil plan")
	}
	if _, e := CompileMergeDirectFlow(nil, 1, 2, MergeBalanced); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := CompileMergeDirectFlowSparse(nil, 1, 2, MergeIntervals); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := CompileMergeDirectFlowSparse([]MergeTerm{{0, 1, 2}, {0, 1, 3}}, 1, 2, MergeBalanced); e != ErrShape {
		t.Fatal(e)
	}
	p, e := CompileMergeDirectFlow([]int64{1, 1, 0, 1, 1, 0, 1, 1}, 2, 4, MergePrefix)
	if e != nil {
		t.Fatal(e)
	}
	w := p.NewWorker()
	if p.RetainedBytes() <= p.Flow().RetainedBytes() || w.RetainedBytes() <= p.Flow().NewLazyWorker().RetainedBytes() {
		t.Fatal("accounting")
	}
	y, x := []int64{11, 12}, []int64{3, 0, 0, 4}
	for _, z := range []struct {
		y, x  []int64
		width int
		mode  MergeFlowMode
	}{
		{y, x, 0, FlowPositive}, {y, x, 1, 255}, {y, x, 1, FlowReady}, {y, x, 1, FlowCredit},
		{y, x[:1], 1, FlowGuarded}, {nil, x, 1, FlowDense}, {x[:2], x, 1, FlowImmediate},
	} {
		s, err := w.Mul(z.y, z.x, z.width, z.mode)
		if err != ErrShape || s != (MergeLazyFlowStats{}) || y[0] != 11 || x[0] != 3 {
			t.Fatal(z, s, err)
		}
	}
	n := testing.AllocsPerRun(30, func() {
		if _, err := w.Mul(y, x, 1, FlowPositive); err != nil {
			panic(err)
		}
	})
	if n != 0 || y[0] != 7 || y[1] != 7 {
		t.Fatal(n, y)
	}
}
