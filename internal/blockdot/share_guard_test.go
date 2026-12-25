//go:build armprobe || chainbench

package blockdot

import (
	"reflect"
	"slices"
	"testing"
)

func guardFeasible(f, n int) bool {
	return n+f+5 <= f*n && 3*n+5*f+5 <= 3*f*n
}

func TestGuardSteps(t *testing.T) {
	p := ShareGuarded.price()
	old, fast := shareBalance(), shareInstructions()
	differences := 0
	for n := 1; n <= 256; n++ {
		prev := 0
		for f := 1; f <= 512; f++ {
			ok := guardFeasible(f, n)
			want := 0
			if ok {
				want = max(0, 13*f*n-7*(n+f+5)-2*(3*n+5*f+5))
			}
			if int(max(0, p.gain(f, n))) != want || p.marginal(f, n) != want-prev {
				t.Fatal("incorrect transition", f, n, want, prev, p.marginal(f, n))
			}
			if fast.gain(f, n) > 0 && !ok {
				t.Fatal("instruction plan grew", f, n)
			}
			if int(max(0, old.gain(f, n))) != want {
				if n != 2 || f < 8 || f > 10 {
					t.Fatal("another exception", f, n)
				}
				differences++
			}
			prev = want
		}
	}
	if differences != 3 || p.marginal(11, 2) != 28 || p.marginal(12, 2) != 9 {
		t.Fatal("missing discontinuity", differences)
	}
}

func TestGuardSearch(t *testing.T) {
	// Include every multiset of up to twelve nonempty three-column
	// rows. In particular there can be eight to eleven users of a pair.
	inputs, savings := 0, 0
	for _, shape := range [][2]int{{12, 3}, {4, 5}, {2, 8}} {
		m, k := shape[0], shape[1]
		rows := make([]uint16, m)
		var walk func(int, uint16)
		walk = func(i int, lo uint16) {
			if i == m {
				inputs++
				savings += checkSharePrice(t, rows, k, ShareGuarded)
				return
			}
			for j := lo; j < 1<<k; j++ {
				rows[i] = j
				walk(i+1, j)
			}
		}
		walk(0, 0)
	}
	t.Log("matrices", inputs, "strict improvements", savings)
	if inputs != 50388+52360+32896 || savings != 7441 {
		t.Fatal("unexpected domain", inputs, savings)
	}
}

func TestGuardRecut(t *testing.T) {
	ptr, ids := shareTestColumns([]uint16{7, 7, 7, 7, 3, 3, 3, 3, 3, 3}, 3)
	old, cost := sharePlan(ptr, ids, 10, 3, shareBalance())
	guard := ShareGuarded.price()
	ends, safe := sharePlan(ptr, ids, 10, 3, guard)
	if !slices.Equal(old, []int{2, 3}) || cost != 293 || !slices.Equal(ends, []int{3}) || safe != 308 {
		t.Fatal("repricing after selecting cuts would give 312", old, cost, ends, safe)
	}
	// A run of six identical columns has residues {0,2} modulo 4.
	// The new optimum needs a cut at 3, so the old lattice cannot be used.
	ptr, ids = shareTestColumns([]uint16{63, 63, 63, 63, 63, 63, 63, 63}, 6)
	for j := 0; j < 6; j++ {
		slices.Sort(ids[ptr[j]:ptr[j+1]])
	}
	var grid cutLatticeGrid
	grid.prepare(ptr, ids, 4)
	if grid.n != 2 || grid.offsets[1] != 2 {
		t.Fatal("counterexample did not reduce the grid")
	}
	ends, safe = shareLattice(ptr, ids, 8, 4, guard)
	if !slices.Equal(ends, []int{3, 6}) || safe != 440 {
		t.Fatal("lost interior cut", ends, safe)
	}
}

func TestGuardProducts(t *testing.T) {
	if p, _ := PickGuardedShare4(nil, 1, 1); p != nil {
		t.Fatal("short input")
	}
	shareCases(func(a, b []int8, m, k int, _ []ShareRule) {
		if k > 517 && m > 1 {
			return
		}
		direct := TryShare4(a, m, k, ShareDirect)
		want, label := direct, ShareDirect
		for _, rule := range []ShareRule{ShareGuarded, ShareA32} {
			p := TryShare4(a, m, k, rule)
			if p == nil || !reflect.DeepEqual(p, TryPrunedShare4(a, m, k, rule)) {
				t.Fatal("plan", m, k, rule)
			}
			checkShareTerms(t, p, a, guardFeasible)
			if p.Bytes()+4*p.WorkLen4() > direct.Bytes() {
				t.Fatal("footprint", m, k, rule)
			}
			if p.StepsA32() < want.StepsA32() || p.StepsA32() == want.StepsA32() &&
				p.Bytes()+4*p.WorkLen4() < want.Bytes()+4*want.WorkLen4() {
				want, label = p, rule
			}
		}
		got, rule := PickGuardedShare4(a, m, k)
		if label != rule || !reflect.DeepEqual(got, want) {
			t.Fatal("selector", m, k, rule, label)
		}
		y := make([]int32, 4*m)
		if got.MulGo4(y, b, make([]uint32, got.WorkLen4())) != nil || !slices.Equal(y, jointReference(a, b, m, k)) {
			t.Fatal("product", m, k)
		}
	})
}
