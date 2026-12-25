package scanbound

import (
	"math/bits"
	"slices"
	"testing"
)

func budgetSteps(sets []uint64) []Step {
	rows := make([]Step, len(sets))
	for i, s := range sets {
		rows[i].Degree = uint16(bits.OnesCount64(s))
		if i > 0 {
			rows[i].Drop = uint16(bits.OnesCount64(sets[i-1] &^ s))
			rows[i].Add = uint16(bits.OnesCount64(s &^ sets[i-1]))
		}
	}
	return rows
}

// Enumerate every partition. Work with reference sets, independently of the
// prefix sums and Step counts in BudgetCosts. For each span, test every root.
func budgetOracle(sets []uint64) []BudgetCost {
	out := make([]BudgetCost, len(sets))
	for j := range out {
		out[j].ExactEnd, out[j].ExactFree = 1<<60, 1<<60
	}
	for cuts := 0; cuts < 1<<(len(sets)-1); cuts++ {
		lo, end, free := 0, 0, 0
		for i, s := range sets {
			if i != lo {
				d := bits.OnesCount64(s ^ sets[i-1])
				end += d
				free += d
			}
			if i+1 == len(sets) || cuts&(1<<i) != 0 {
				best := 65
				for _, root := range sets[lo : i+1] {
					best = min(best, bits.OnesCount64(root))
				}
				free += best
				end += min(bits.OnesCount64(sets[lo]), bits.OnesCount64(s))
				lo = i + 1
			}
		}
		j := bits.OnesCount(uint(cuts))
		out[j].ExactEnd = min(out[j].ExactEnd, int64(end))
		out[j].ExactFree = min(out[j].ExactFree, int64(free))
	}
	for i := range out {
		out[i].End, out[i].Free = 1<<60, 1<<60
		for _, v := range out[:i+1] {
			out[i].End = min(out[i].End, v.ExactEnd)
			out[i].Free = min(out[i].Free, v.ExactFree)
		}
	}
	return out
}

func TestBudgetExhaustive(t *testing.T) {
	for n := 1; n <= 6; n++ {
		sets := make([]uint64, n)
		for mask := 0; mask < 1<<(3*n); mask++ {
			for i := range sets {
				sets[i] = uint64(mask >> (3 * i) & 7)
			}
			cost := BudgetCosts(budgetSteps(sets), n)
			if want := budgetOracle(sets); !slices.Equal(cost, want) {
				t.Fatal(sets, cost, want)
			}
			for k := 1; k <= n; k++ {
				for b := 0; b <= n-k; b++ {
					p, q := BudgetWorst(k, b)
					if q*cost[k+b-1].End > p*cost[k-1].Free {
						t.Fatal("budget bound", sets, k, b, cost)
					}
				}
				if 1 < k && k < n && 2*cost[k-1].ExactFree > cost[k-2].ExactFree+cost[k].ExactFree {
					t.Fatal("nonconvex relaxed optimum", sets, k, cost)
				}
			}
		}
	}
}

func TestBudgetTight(t *testing.T) {
	// Each label has a distinct, nonempty incidence. The two families reach
	// the descending and flat parts of the bound, respectively.
	for k := 1; k <= 21; k++ {
		var empty, shared []uint64
		for i := 0; i < k; i++ {
			empty = append(empty, 1<<(2*i), 0, 2<<(2*i))
			shared = append(shared, 3<<(3*i), 2<<(3*i), 6<<(3*i))
		}
		a := BudgetCosts(budgetSteps(empty), 2*k)
		c := BudgetCosts(budgetSteps(shared), 2*k)
		if a[k-1].Free != int64(2*k) || c[k-1].Free != int64(3*k) {
			t.Fatal("relaxed", k, a, c)
		}
		for b := 0; b <= k; b++ {
			p, q := BudgetWorst(k, b)
			x, y := a[k+b-1].End, c[k+b-1].End
			if x != int64(3*k-b) || y != int64(4*k) || q*max(3*x, 2*y) != p*int64(6*k) {
				t.Fatal("tightness", k, b, x, y, p, q)
			}
		}
	}
}

func TestBudgetUnsupported(t *testing.T) {
	rows := budgetSteps([]uint64{1, 6, 2, 5})
	want := []BudgetCost{
		{End: 8, Free: 8, ExactEnd: 8, ExactFree: 8},
		{End: 7, Free: 6, ExactEnd: 7, ExactFree: 6},
		{End: 5, Free: 5, ExactEnd: 5, ExactFree: 5},
		{End: 5, Free: 5, ExactEnd: 6, ExactFree: 6},
	}
	for k := 1; k <= 5; k++ {
		if v := BudgetCosts(rows, k); !slices.Equal(v, want[:min(k, 4)]) {
			t.Fatal(k, v)
		}
	}
}

func TestBudgetBoundaries(t *testing.T) {
	if len(BudgetCosts(nil, 2)) != 0 {
		t.Fatal("nonempty result")
	}
	rows := []Step{{Degree: 65535}, {Degree: 65535, Drop: 65535, Add: 65535}}
	if v := BudgetCosts(rows, 2); v[0].End != 196605 || v[1].End != 131070 {
		t.Fatal(v)
	}
	for _, bad := range []func(){
		func() { BudgetCosts(rows, 0) },
		func() { BudgetCosts([]Step{{Add: 1}}, 1) },
		func() { BudgetCosts([]Step{{}, {Degree: 2, Add: 1}}, 1) },
		func() { BudgetCosts([]Step{{}, {Drop: 1, Add: 1}}, 1) },
		func() { BudgetWorst(0, 0) },
		func() { BudgetWorst(1, -1) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted invalid input")
				}
			}()
			bad()
		}()
	}
}
