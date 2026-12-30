package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// The oracle explicitly branches at every cached sum. A hit does not
// visit children. Rebuilding can make them available for the next row.
// It then tries every subset of the available values. There is no
// subtree pricing, lifetime analysis, or merging of repeated rows here.
type slotAction struct{ made, adds int }

func slotOracle(a tapeGraph, slots int) int {
	atoms := a.inputs + len(a.products)
	label := make([]int, len(a.gates))
	h := 0
	for i, v := range a.gates {
		if v.uses > 1 {
			label[i] = 1 << h
			h++
		}
	}
	var eval func(int, int) []slotAction
	eval = func(w, old int) []slotAction {
		if w <= atoms {
			return []slotAction{{}}
		}
		i := w - atoms - 1
		v := a.gates[i]
		var actions []slotAction
		if old&label[i] != 0 {
			actions = append(actions, slotAction{})
		}
		left, right := eval(v.x, old), eval(v.y, old)
		for _, x := range left {
			for _, y := range right {
				actions = append(actions, slotAction{
					x.made | y.made | label[i], x.adds + y.adds + 1,
				})
			}
		}
		return actions
	}
	const inf = 1 << 28
	best := make([]int, 1<<h)
	for i := 1; i < len(best); i++ {
		best[i] = inf
	}
	for _, w := range a.roots {
		next := make([]int, len(best))
		for i := range next {
			next[i] = inf
		}
		for old, cost := range best {
			if cost == inf {
				continue
			}
			for _, x := range eval(w, old) {
				all := x.made | old
				for set := all; ; set = (set - 1) & all {
					if bits.OnesCount(uint(set)) <= slots {
						next[set] = min(next[set], cost+x.adds)
					}
					if set == 0 {
						break
					}
				}
			}
		}
		best = next
	}
	return best[0]
}

func checkMergeSlots(t *testing.T, a []int64, m, n int, opt MergeOptions) {
	t.Helper()
	tree, err := CompileMerge(a, m, n, opt)
	if err != nil {
		t.Fatal(err)
	}
	graph := unpackTape(&tree.program)
	h := 0
	for _, g := range graph.gates {
		if g.uses > 1 {
			h++
		}
	}
	if h > 10 {
		t.Fatalf("fixture too large for oracle: %d", h)
	}
	full := uint64(tree.stats(opt.ByRows).Additions)
	noReuse := uint64(slotOracle(graph, 0))
	one, err := tree.OneSlot()
	if err != nil {
		t.Fatal(err)
	}
	peak := -1
	for k := 0; k <= h+1; k++ {
		want := uint64(slotOracle(graph, k))
		got, err := tree.SlotBounds(k)
		if err != nil {
			t.Fatal(err)
		}
		if k == 0 {
			peak = got.FullSlots
		}
		if got.Slots != k || got.Named != h || got.ByRows != opt.ByRows ||
			got.NoReuse != noReuse || got.FullReuse != full ||
			got.FullSlots != peak || peak < 0 || peak > h ||
			(k >= peak) != (want == full) ||
			got.Lower < full || got.Upper > noReuse ||
			got.Lower > want || got.Upper < want ||
			(k <= 1 || k >= peak) && got.Lower != got.Upper ||
			k == 1 && want != one {
			t.Fatalf("matrix=%v shape=%dx%d options=%+v want=%d one=%d got=%+v", a, m, n, opt, want, one, got)
		}
	}
}

func TestMergeOneSlotBinary(t *testing.T) {
	a := make([]int64, 12)
	for mask := range 1 << len(a) {
		for j := range a {
			a[j] = int64(mask >> j & 1)
		}
		for _, mode := range []MergeMode{MergeBalanced, MergePrefix} {
			checkMergeSlots(t, a, 3, 4, MergeOptions{Mode: mode})
		}
	}
}

func TestMergeOneSlotSigned(t *testing.T) {
	rng := rand.New(rand.NewPCG(50354, 614))
	for i := range 100 {
		m, n := 1+rng.IntN(6), 1+rng.IntN(6)
		a := make([]int64, m*n)
		for j := range a {
			a[j] = int64(rng.IntN(3) - 1)
			if j >= n && i%3 == 0 && j%n != 0 {
				a[j] = a[j-n]
			}
		}
		if i%4 == 0 {
			a[0], a[len(a)-1] = -1<<63, 1<<63-1
		}
		for _, tr := range []bool{false, true} {
			mode := []MergeMode{MergeBalanced, MergePrefix, MergeIntervals}[i%3]
			checkMergeSlots(t, a, m, n, MergeOptions{Mode: mode, ByRows: tr})
		}
	}
}

func TestMergeOneSlotExamples(t *testing.T) {
	for _, tc := range []struct {
		n      int
		rows   []int
		mode   MergeMode
		lo, hi []uint64
	}{
		{3, []int{7, 7, 3}, MergePrefix, []uint64{5, 3, 2}, []uint64{5, 3, 2}},
		// The two flow bounds can both differ from the exact cost at k=2.
		{6, []int{7, 58, 46, 20, 52, 60, 50, 55, 40}, MergeBalanced,
			[]uint64{21, 17, 14, 13, 12}, []uint64{21, 17, 16, 14, 12}},
		// Three disjoint reusable sums, so the bounds are tight at every k.
		{6, []int{3, 12, 48, 3, 12, 48}, MergeBalanced,
			[]uint64{6, 5, 4, 3}, []uint64{6, 5, 4, 3}},
		{5, []int{31, 31, 31, 31, 31, 31, 31, 31, 31, 15, 7}, MergePrefix,
			[]uint64{41, 7, 5, 4}, []uint64{41, 7, 6, 4}},
	} {
		a := make([]int64, len(tc.rows)*tc.n)
		for i, row := range tc.rows {
			for j := range tc.n {
				a[i*tc.n+j] = int64(row >> j & 1)
			}
		}
		opt := MergeOptions{Mode: tc.mode}
		checkMergeSlots(t, a, len(tc.rows), tc.n, opt)
		tree, err := CompileMerge(a, len(tc.rows), tc.n, opt)
		if err != nil {
			t.Fatal(err)
		}
		for k, lo := range tc.lo {
			b, err := tree.SlotBounds(k)
			if err != nil || b.Lower != lo || b.Upper != tc.hi[k] {
				t.Fatal(tc, k, b, err)
			}
		}
	}
}

func TestMergeOneSlotLongRun(t *testing.T) {
	// A long prefix followed by one more input. The longer sum is
	// repeated, then the prefix is needed on its own. Avoid building
	// the dense matrix with over 2^32 entries.
	const d, repeat = 65539, 70000
	b := linearBuilder{inputs: d, limit: d}
	u := wire(1)
	for i := 2; i < d; i++ {
		u = b.add(u, wire(i))
	}
	v := b.add(u, wire(d))
	roots := make([]wire, repeat+1)
	for i := range repeat {
		roots[i] = v
	}
	roots[repeat] = u
	p, ok := b.finish(roots)
	if !ok {
		t.Fatal("build long prefix")
	}
	tree := MergeTree{program: p}
	got, err := tree.SlotBounds(1)
	want := MergeSlotBounds{
		Slots: 1, Named: 2, FullSlots: 2,
		NoReuse: uint64(repeat)*(d-1) + d - 2, FullReuse: d - 1,
		Lower: d - 1 + min(repeat-1, d-2), Upper: d - 1 + min(repeat-1, d-2),
	}
	if err != nil || got != want {
		t.Fatal(got, want, err)
	}
	all, err := tree.SlotBounds(int(^uint(0) >> 1))
	if err != nil || all.Lower != d-1 || all.Upper != all.Lower {
		t.Fatal(all, err)
	}
}

func TestMergeOneSlotFlow(t *testing.T) {
	rng := rand.New(rand.NewPCG(53711, 819))
	for range 160 {
		n, count := 2+rng.IntN(7), 1+rng.IntN(11)
		g := slotGraph{tape: &tapeGraph{roots: make([]int, n)}}
		for i := range count {
			s := rng.IntN(n - 1)
			e := s + 1 + rng.IntN(n-s-1)
			w := 1 + rng.IntN(13)
			g.nodes = append(g.nodes, slotNode{own: w, all: w + rng.IntN(17)})
			g.gaps = append(g.gaps, slotGap{s, e, i})
		}
		k := 1 + rng.IntN(4)
		want := [2]uint64{1 << 60, 1 << 60}
		load := make([]int, n)
		for mask := range 1 << count {
			clear(load)
			var lost [2]uint64
			peak := 0
			for j, e := range g.gaps {
				if mask>>j&1 == 0 {
					lost[0] += uint64(g.nodes[j].own)
					lost[1] += uint64(g.nodes[j].all)
					continue
				}
				for i := e.from; i < e.to; i++ {
					load[i]++
					peak = max(peak, load[i])
				}
			}
			if peak <= k {
				for i := range want {
					want[i] = min(want[i], lost[i])
				}
			}
		}
		flow := newSlotFlow(g, k)
		got := [2]uint64{flow.missed(false), flow.missed(true)}
		if got != want {
			t.Fatal(k, g.gaps, g.nodes, got, want)
		}
	}
}

func TestMergeOneSlotInvalid(t *testing.T) {
	for _, p := range []*MergeTree{nil, {}} {
		if _, err := p.OneSlot(); err != ErrShape {
			t.Fatal(err)
		}
	}
	p, err := CompileMerge([]int64{1}, 1, 1, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.SlotBounds(-1); err != ErrShape {
		t.Fatal(err)
	}
}
