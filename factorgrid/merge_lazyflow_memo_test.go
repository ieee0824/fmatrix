package factorgrid

import "testing"

func TestMergeLazyMemoCollapsed(t *testing.T) {
	const m = 8
	const d = m + 2
	a := make([]int64, m*d)
	for i := range m {
		a[i*d], a[i*d+i+1], a[i*d+d-1] = 1, 1, 1
	}
	p := lazyFlowPlan(t, a, m, d, MergePrefix)
	w, err := p.NewLazyMemoWorker(1)
	if err != nil || w.RetainedBytes() <= p.NewLazyWorker().RetainedBytes() {
		t.Fatal(err)
	}
	x, y := make([]int64, d), make([]int64, m)
	for _, q := range []int64{3, -2, 4, -2, 1} {
		x[0], x[d-1] = 2, q
		lazyFlowCheck(t, p, w, p.NewWorker(), a, x, 1)
		s, err := w.Mul(y, x, 1, FlowReady)
		var zero uint64
		if q == -2 {
			zero = m
		}
		if err != nil || s.Adds != 1 || s.Reused != m-1 || s.Cancelled != zero || s.Negations != 0 ||
			s.Reference().Adds != m || y[0] != 2+q {
			t.Fatal(q, y, s, err)
		}
	}
	n := testing.AllocsPerRun(30, func() {
		if _, err := w.Mul(y, x, 1, FlowPositive); err != nil {
			panic(err)
		}
	})
	if n != 0 {
		t.Fatal(n)
	}
}

func TestMergeLazyMemoOpposite(t *testing.T) {
	// A repaired singleton is a negative virtual word. Its sum may
	// be the negative of a previous key, even with positive sinks.
	a := []int64{1, -1, -1, 0, 1, 1}
	p := lazyFlowPlan(t, a, 2, 3, MergePrefix)
	w, err := p.NewLazyMemoWorker(1)
	if err != nil {
		t.Fatal(err)
	}
	x := []int64{0, 2, 3}
	lazyFlowCheck(t, p, w, p.NewWorker(), a, x, 1)
	y := make([]int64, 2)
	s, err := w.Mul(y, x, 1, FlowImmediate)
	if err != nil || y[0] != -5 || y[1] != 5 || s.Reused != 1 || s.Adds != 1 ||
		s.VirtualRepairs != 1 || s.Negations != 1 {
		t.Fatal(s, y, err)
	}
}

func TestMergeLazyMemoReplacement(t *testing.T) {
	tab := lazyFlowTable{slots: make([]lazyFlowEntry, 1)}
	if tab.findOrInsert(-2, 1, 4) != 0 || tab.findOrInsert(1, -2, 5) != 4 ||
		tab.findOrInsert(2, -1, 6) != -4 || tab.findOrInsert(1, 2, 7) != 0 ||
		tab.findOrInsert(2, 1, 8) != 7 || tab.findOrInsert(-2, 1, 9) != 0 {
		t.Fatal("cache key or replacement")
	}
	tab.reset()
	if tab.head != 0 || tab.slots[0] != (lazyFlowEntry{}) || tab.findOrInsert(1, -2, 10) != 0 {
		t.Fatal("column reset")
	}
}

func TestMergeLazyMemoRandom(t *testing.T) {
	for _, entries := range []int{1, 7, 101} {
		lazyFlowRandom(t, func(p *MergeFlow) *MergeLazyFlowWorker {
			w, err := p.NewLazyMemoWorker(entries)
			if err != nil {
				t.Fatal(err)
			}
			return w
		})
	}
}

func TestMergeLazyMemoBounds(t *testing.T) {
	p := lazyFlowPlan(t, []int64{1, 2}, 1, 2, MergePrefix)
	for _, n := range []int{-1, twoSideLimit + 1} {
		if w, err := p.NewLazyMemoWorker(n); err != ErrShape || w != nil {
			t.Fatal(w, err)
		}
	}
	w, err := p.NewLazyMemoWorker(0)
	if err != nil || w.cache != nil {
		t.Fatal(w, err)
	}
	if w, err = (*MergeFlow)(nil).NewLazyMemoWorker(1); err != ErrShape || w != nil {
		t.Fatal(w, err)
	}
}
