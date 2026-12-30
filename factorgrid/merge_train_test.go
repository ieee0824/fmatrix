package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Physical restrictions with a global sign. This intentionally
// does not use the history scan, the split sweep or wire IDs.
func trainOracle(a, x []int64, m, d, width, l, t, r int) trainCell {
	seen := make(map[[12]int64]bool)
	var q trainCell
	for i := range m {
		var key [12]int64
		left, right := false, false
		var sign int64
		for j := l; j < r; j++ {
			v := a[i*d+j]
			if v == 0 {
				continue
			}
			if j < t {
				left = true
			} else {
				right = true
			}
			if sign == 0 && v != -v {
				sign = v
			}
			key[j-l] = v
		}
		if !left || !right {
			continue
		}
		if sign < 0 {
			for j := range key {
				key[j] = -key[j]
			}
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		q.static++
		for lane := range width {
			var u, v uint64
			for j := l; j < r; j++ {
				b := uint64(a[i*d+j]) * uint64(x[j*width+lane])
				if j < t {
					u += b
				} else {
					v += b
				}
			}
			if u != 0 {
				q.left++
			}
			if v != 0 {
				q.right++
			}
			if u+v != 0 {
				q.result++
			} else if u != 0 {
				q.cancel++
			}
		}
	}
	return q
}

func trainDirectSplits(t *testing.T, a, x []int64, m, d, width int) {
	t.Helper()
	// This test keeps even empty columns and singleton rows, so all
	// positions in the sweep can be checked against physical indices.
	var e []mergeEntry
	rows := 0
	for j := range m {
		start := len(e)
		for k, c := range a[j*d : (j+1)*d] {
			if c != 0 {
				e = append(e, mergeEntry{k, rows, c})
			}
		}
		if len(e) != start {
			rows++
		}
	}
	orig := make([]int, d)
	for j := range orig {
		orig[j] = j
	}
	st := MergeTrainStats{Splits: uint64((d - 1) * d * (d + 1) / 6)}
	z := newTrainSweep(e, orig, rows, x, width, &st)
	for _, mode := range []MergeTrainMode{TrainBounds, TrainExact, TrainExact, TrainLinear, TrainRuns} {
		if mode == TrainExact {
			z.outlier = !z.outlier
		}
		visited := 0
		z.solve(MergeTrainOptions{Mode: mode}, func(l, k, r int, q trainCell) {
			want := trainOracle(a, x, m, d, width, l, k, r)
			if mode == TrainRuns {
				lower, higher := q.prices(width, MergeTrainOptions{Mode: mode})
				price := 2*(want.left+want.right) - want.result - want.cancel
				if q.cancel > want.cancel || q.cancel+q.unseen < want.cancel || price < lower || price > higher || 5*higher > 6*lower {
					t.Fatalf("gap cover %d %d %d got %+v want %+v", l, k, r, q, want)
				}
				want.cancel, want.unseen = q.cancel, q.unseen
			} else if mode != TrainExact {
				want.cancel = 0
			}
			if q != want {
				t.Fatalf("split %d %d %d, d=%d width=%d A=%v x=%v got %+v want %+v", l, k, r, d, width, a, x, q, want)
			}
			visited++
		})
		if visited != (d-1)*d*(d+1)/6 {
			t.Fatal("split count", visited)
		}
	}
}

func trainFuzzData(g *rand.Rand, m, d, width int) ([]int64, []int64) {
	pool := []int64{0, 0, 0, 0, 1, -1, 1, -1, -2, 2, -1 << 63, 1 << 62, 1 << 62, 3}
	sample := func() int64 { return pool[g.IntN(len(pool))] }
	a, x := make([]int64, m*d), make([]int64, d*width)
	for i := range a {
		a[i] = sample()
		if i >= d && g.IntN(4) == 0 {
			a[i] = -a[i-d]
		}
	}
	for j := range x {
		x[j] = sample()
	}
	if m >= 3 {
		for j := range d {
			a[2*d+j] = -a[j]
		}
	}
	return a, x
}

func TestTrainSplitSweep(t *testing.T) {
	g := rand.New(rand.NewPCG(1001, 21))
	for iter := range 240 {
		m, d, width := 1+g.IntN(13), 1+g.IntN(10), 1+g.IntN(4)
		a, x := trainFuzzData(g, m, d, width)
		if iter%11 == 0 {
			clear(x)
		}
		if iter%17 == 0 {
			clear(a)
		}
		if iter%13 == 0 {
			for j := range a {
				a[j] = -1 << 63
			}
		}
		trainDirectSplits(t, a, x, m, d, width)
	}
}

// Each entry corresponds to one ordered tree. Keep all ties.
type trainBill struct{ cost, hi, linear uint64 }

func trainAll(a, x []int64, m, d, width, l, r int, fee uint32) []trainBill {
	if r == l+1 {
		return []trainBill{{}}
	}
	var list []trainBill
	for k := l + 1; k < r; k++ {
		s := trainOracle(a, x, m, d, width, l, k, r)
		u, c := s.left+s.right, s.result
		b := 2*u - c + int64(fee)*s.static
		z := trainBill{uint64(b - s.cancel), uint64(b - max(0, s.left-c, s.right-c)), uint64(9*u - 3*c + 5*int64(fee)*s.static)}
		left, right := trainAll(a, x, m, d, width, l, k, fee), trainAll(a, x, m, d, width, k, r, fee)
		for _, x := range left {
			for _, y := range right {
				list = append(list, trainBill{x.cost + y.cost + z.cost, x.hi + y.hi + z.hi, x.linear + y.linear + z.linear})
			}
		}
	}
	return list
}

func trainCheckPrice(t *testing.T, a, x []int64, m, d, width int, fee uint32) {
	t.Helper()
	all := trainAll(a, x, m, d, width, 0, d, fee)
	best := all[0]
	for _, z := range all {
		best.cost = min(best.cost, z.cost)
		best.hi = min(best.hi, z.hi)
		best.linear = min(best.linear, z.linear)
	}
	var e []MergeTerm
	for i, v := range a {
		if v != 0 {
			e = append(e, MergeTerm{i / d, i % d, v})
		}
	}
	slices.Reverse(e)
	for _, mode := range []MergeTrainMode{TrainAuto, TrainExact, TrainBounds, TrainLinear, TrainRuns} {
		opt := MergeTrainOptions{Mode: mode, Static: fee}
		p, s, err := CompileMergeTrain(a, m, d, x, width, opt)
		if err != nil {
			t.Fatal(err)
		}
		peer, st, err := CompileMergeTrainSparse(e, m, d, x, width, opt)
		if err != nil || s != st || p.Layout() != peer.Layout() {
			t.Fatal(s, st, err)
		}
		hi := best.cost
		if mode == TrainBounds {
			hi = best.hi
		}
		if mode == TrainRuns {
			hi = s.Lower * 6 / 5
		}
		if mode == TrainLinear {
			hi = best.linear / 5
		}
		if s.Lower > best.cost || s.Price < best.cost || s.Upper != hi || s.Price > s.Upper ||
			5*s.Upper > 6*s.Lower || s.Exact() && s.Price != best.cost {
			t.Fatalf("A=%v x=%v d=%d width=%d fee=%d got %+v best %+v", a, x, d, width, fee, s, best)
		}
		if mode == TrainAuto && s.Mode != TrainExact || s.Mode == TrainExact && !s.Exact() {
			t.Fatal(s)
		}
		var witness bool
		for _, v := range all {
			if s.Price == v.cost && (mode != TrainBounds || v.hi == best.hi) && (mode != TrainLinear || v.linear == best.linear) {
				witness = true
			}
		}
		if !witness {
			t.Fatal("no minimizing tree for price", s, best)
		}
		for _, plan := range []*MergeFlow{p, peer} {
			w := plan.NewWorker()
			y := make([]int64, m*width)
			got, err := w.Mul(y, x, width, FlowReady)
			if err != nil || !slices.Equal(y, flowOracle(a, x, m, d, width)) || s.Edges != got.Edges ||
				s.Adds != got.Adds || s.Cancelled != got.Cancelled || s.Pairs != plan.Layout().Pairs ||
				s.Price != s.Edges+s.Adds+uint64(fee)*uint64(s.Pairs) {
				t.Fatal("dynamic recount", s, got, err)
			}
			// The sample does not constrain the values or width at runtime.
			b := make([]int64, d*2)
			for i := range b {
				b[i] = int64(i)*1781 - 93
			}
			flowTestWorker(t, plan, w, b, flowOracle(a, b, m, d, 2), 2)
		}
	}
}

func TestTrainEveryTree(t *testing.T) {
	g := rand.New(rand.NewPCG(129, 104))
	for iter := range 125 {
		m, d, width := 1+g.IntN(9), 1+g.IntN(6), 1+g.IntN(4)
		a, x := trainFuzzData(g, m, d, width)
		if iter%7 == 0 {
			for i := 1; i < d; i += 2 {
				for j := range m {
					a[j*d+i] = 0
				}
			}
		}
		if iter%13 == 0 {
			clear(x)
		}
		if iter%11 == 0 {
			clear(a)
		}
		trainCheckPrice(t, a, x, m, d, width, []uint32{0, 0, 3, 1<<32 - 1}[iter%4])
	}
}

func TestTrainRunsAndLimits(t *testing.T) {
	const d = 48
	a, x := make([]int64, d), make([]int64, d)
	for j := range a {
		a[j] = 1
	}
	call := func(o MergeTrainOptions) (MergeTrainStats, error) {
		_, s, e := CompileMergeTrain(a, 1, d, x, 1, o)
		return s, e
	}
	s, e := call(MergeTrainOptions{})
	if e != nil || s.Positions != d+1 || s.PairRuns != 0 || s.TripleRuns != 0 || s.Price != 0 {
		t.Fatal(s, e)
	}
	for j := range x {
		x[j] = 1 - int64(2*(j%2))
	}
	s, e = call(MergeTrainOptions{})
	const n = d / 2
	if e != nil || s.PairRuns != (n+1)*n+n*(n-1) ||
		s.TripleRuns != ((n+1)*n*(n-1)+n*(n-1)*(n-2))/6 {
		t.Fatal(s, e)
	}
	if s.Corrections != 0 || s.BinaryExtra != 0 {
		t.Fatal("alternating prefixes", s)
	}
	// A third recurring prefix no longer belongs to the binary window.
	for j := range x {
		x[j] = []int64{1, 1, -2}[j%3]
	}
	s, e = call(MergeTrainOptions{})
	if e != nil || s.Corrections == 0 || s.Corrections > s.TripleRuns {
		t.Fatal(s, e)
	}
	floor := s.Checks - s.Corrections
	b, e := call(MergeTrainOptions{Checks: floor})
	if e != nil || b.Mode != TrainRuns || b.Checks != floor || b.Lower > s.Price || s.Price > b.Price {
		t.Fatal(b, e)
	}
	for _, bad := range []MergeTrainOptions{
		{MaxPositions: d}, {Checks: floor - 1}, {Mode: TrainExact, Checks: s.Checks - 1},
	} {
		if _, e = call(bad); e != ErrMergeLimit {
			t.Fatal(bad, e)
		}
	}
	for _, bad := range []MergeTrainOptions{{Mode: 255}, {MaxPositions: -1}, {MaxPositions: twoSideLimit + 1}} {
		if _, e = call(bad); e != ErrShape {
			t.Fatal(bad, e)
		}
	}
	for _, test := range []struct {
		d, width int
		x        []int64
	}{{0, 1, x}, {d, -1, x}, {d, 1, nil}, {d, 2, x}} {
		if p, _, err := CompileMergeTrain(a, 1, test.d, test.x, test.width, MergeTrainOptions{}); p != nil || err != ErrShape {
			t.Fatal(test, err)
		}
	}
	for _, terms := range [][]MergeTerm{
		{{0, 0, 1}, {0, 0, -1}}, {{0, 0, 0}}, {{-1, 0, 5}}, {{0, d, 1}},
	} {
		if _, _, err := CompileMergeTrainSparse(terms, 1, d, x, 1, MergeTrainOptions{}); err != ErrShape {
			t.Fatal(terms, err)
		}
	}
}

func TestTrainFiveColumns(t *testing.T) {
	// The linear proxy chooses a strictly more expensive tree. Keeping
	// separate transfer counts recognizes the exact optimum here.
	const k = 10
	var a []int64
	for i := int64(1); i <= k; i++ {
		for j := int64(1); j <= k; j++ {
			a = append(a, 100*k+j%(3*k/5-1), i+1, -i, 3*k+j, -(3*k + j + 1))
		}
	}
	x := []int64{1, 1, 1, 1, 1}
	trainCheckPrice(t, a, x, k*k, 5, 1, 0)
	for _, v := range []struct {
		mode MergeTrainMode
		cost uint64
	}{{TrainExact, 460}, {TrainBounds, 460}, {TrainLinear, 510}} {
		_, s, e := CompileMergeTrain(a, k*k, 5, x, 1, MergeTrainOptions{Mode: v.mode})
		if e != nil || s.Price != v.cost {
			t.Fatal(v, s, e)
		}
	}
}

func TestTrainExceptionalRun(t *testing.T) {
	const d = 50
	a, x := make([]int64, d), make([]int64, d)
	for j := range x {
		a[j] = 1
		x[j] = 1 - 2*int64(j%2)
	}
	x[23], x[24] = 1, -1
	_, s, e := CompileMergeTrain(a, 1, d, x, 1, MergeTrainOptions{Mode: TrainExact})
	if e != nil || s.OutlierExtra >= s.BinaryExtra || s.Corrections != s.OutlierExtra || s.Corrections != 625 {
		t.Fatal("single exceptional prefix", s, e)
	}
}

// Repeated labels, skipped columns, long runs and nontrivial
// representatives. Try each exact window regardless of its budget.
func TestTrainWindowVariants(t *testing.T) {
	g := rand.New(rand.NewPCG(9821, 349))
	for iter := range 120 {
		const d = 11
		w := 1 + g.IntN(3)
		m := 1 + g.IntN(6)
		x := make([]int64, d*w)
		a := make([]int64, m*d)
		for i := range a {
			a[i] = 1
			if i >= d && g.IntN(3) == 0 {
				a[i] = int64(g.IntN(4)) - 2
			}
		}
		for lane := range w {
			var prev int64
			types := 2 + g.IntN(3)
			for j := range d {
				next := int64(g.IntN(types))
				if iter%3 == 0 {
					next = int64((j + 1) % 2)
				}
				if iter%4 == 0 && j == 4 {
					next = 3
				}
				x[j*w+lane] = next - prev
				prev = next
			}
		}
		trainDirectSplits(t, a, x, m, d, w)
	}
}

func TestTrainBitPacking(t *testing.T) {
	const m, d, w = 100, 12, 3
	a := make([]int64, m*d)
	x := make([]int64, w*d)
	for i := range m {
		for j := range d {
			if i%3 == 0 && j == i%d {
				continue
			}
			a[i*d+j] = int64(i + 1)
		}
	}
	for i := range d {
		x[i*w] = []int64{1, 1, -2}[i%3]
		x[i*w+1] = []int64{-2, 1, 1}[i%3]
		if i < 4 {
			x[i*w+2] = 1
		}
	}
	trainDirectSplits(t, a, x, m, d, w)
	p, s, e := CompileMergeTrain(a, m, d, x, w, MergeTrainOptions{Mode: TrainExact})
	if e != nil || s.Packed <= 64 || s.Packed >= m*w || s.Corrections >= min(s.BinaryExtra, s.OutlierExtra) {
		t.Fatal("no packed savings", s, e)
	}
	var best uint64
	for j := 0; j < 4; j++ {
		y := make([]int64, m*w)
		used, err := p.NewWorker().Mul(y, x, w, []MergeFlowMode{FlowDeferred, FlowReady, FlowPositive, FlowGuarded}[j])
		if err != nil || !slices.Equal(y, flowOracle(a, x, m, d, w)) {
			t.Fatal(err)
		}
		best = used.Edges + used.Adds
		if s.Lower != best || s.Upper != best || s.Price != best {
			t.Fatal(s, best)
		}
	}
}
