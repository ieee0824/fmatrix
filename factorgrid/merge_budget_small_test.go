package factorgrid

import (
	"slices"
	"testing"
)

func budgetSmallTestSplits(h MergeHierarchy) uint64 {
	var fee uint64
	for _, m := range h {
		b := uint64(m)
		fee += (b*b*b - b) / 6
	}
	return fee
}

func budgetSmallTestWitness(t *testing.T, d, b, w int, extra uint64) {
	t.Helper()
	h, ok := budgetSmall(d, b, w)
	if !ok {
		t.Fatalf("missing design d=%d B=%d w=%d", d, b, w)
	}
	got, err := MergeHierarchyTransposeRatio(d, h)
	if err != nil || got > w || slices.Max(h) > b {
		t.Fatalf("invalid design d=%d B=%d w=%d got=%d err=%v", d, b, w, got, err)
	}
	if cost := budgetSmallTestSplits(h); cost != extra+uint64(d-1) {
		t.Fatalf("d=%d B=%d w=%d splits=%d want=%d", d, b, w, cost, extra+uint64(d-1))
	}
}

// Enumerate arbitrary ordered hierarchies. The oracle counts interval
// covers directly, without using the normal form or budget recurrence.
func TestMergeBudgetSmallAllTrees(t *testing.T) {
	for d := 3; d <= 8; d++ {
		var best [9][9]uint64
		degreeCoverTestTrees(d, func(h MergeHierarchy) {
			worst, peak := degreeCoverTestOracle(t, d, h)
			fee := budgetSmallTestSplits(h)
			for b := peak; b <= d; b++ {
				for w := worst; w <= d; w++ {
					if best[b][w] == 0 || fee < best[b][w] {
						best[b][w] = fee
					}
				}
			}
		})
		for b := 3; b <= d; b++ {
			for w := 1; w < degreeCoverRatio(d, 2); w++ {
				if best[b][w] == 0 {
					if _, ok := budgetSmall(d, b, w); ok {
						t.Fatalf("infeasible d=%d B=%d w=%d", d, b, w)
					}
					continue
				}
				budgetSmallTestWitness(t, d, b, w, best[b][w]-uint64(d-1))
			}
		}
	}
}

// Max-plus convolution over individual child budgets. This independent
// implementation of the normal form uses neither equal shares nor a
// search over aggregate counts or sorted gains.
func budgetSmallTestFrontier(w, degree, limit int) []int {
	join := func(x, y []int) []int {
		z := make([]int, limit+1)
		for e := range z {
			for k := 0; k <= e; k++ {
				z[e] = max(z[e], x[k]+y[e-k])
			}
		}
		return z
	}
	f := make([][][]int, w+1)
	for a := 0; a <= w; a++ {
		f[a] = make([][]int, w+1)
		for b := 0; b <= w && a+b <= w+1; b++ {
			if a == 0 || b == 0 {
				v := make([]int, limit+1)
				for i := range v {
					v[i] = 1
				}
				f[a][b] = v
				continue
			}
			group := join(f[a-1][b], f[a][b-1])
			best := slices.Clone(group)
			for m := 3; m <= degree; m++ {
				fee := (m*m*m-m)/6 - (m - 1)
				if fee > limit {
					break
				}
				group = join(group, f[a-1][b-1])
				for e := fee; e <= limit; e++ {
					best[e] = max(best[e], group[e-fee])
				}
			}
			f[a][b] = best
		}
	}
	total := make([]int, limit+1)
	for a := 1; a <= w; a++ {
		total = join(total, f[a][w+1-a])
	}
	return total
}

func TestMergeBudgetSmallFrontier(t *testing.T) {
	for b := 3; b <= 8; b++ {
		end, room := 4, 140
		if b == 3 {
			end, room = 10, 64
		}
		for w := 1; w <= end; w++ {
			capacity := budgetSmallTestFrontier(w, b, room)
			for e := 1; e <= room; e++ {
				first, last := max(b, capacity[e-1]+1), capacity[e]
				for d := first; d <= last; d++ {
					if w > 5 && d != first && d != last {
						continue
					}
					budgetSmallTestWitness(t, d, b, w, uint64(e))
				}
			}
		}
	}
}

func TestMergeBudgetSmallGaps(t *testing.T) {
	for _, z := range []struct {
		d, b, w int
		extra   uint64
	}{
		{8, 3, 2, 4}, {10, 3, 2, 8}, {15, 3, 3, 2},
		{28, 4, 3, 27}, {31, 5, 3, 36}, {39, 4, 4, 8},
		{41, 4, 4, 10}, {42, 4, 4, 12}, {1310, 3, 9, 14},
	} {
		budgetSmallTestWitness(t, z.d, z.b, z.w, z.extra)
	}
	for _, z := range [][3]int{
		{0, 3, 1}, {3, 0, 1}, {10, 3, 0}, {11, 3, 2},
		{linearMax + 1, 3, 20}, {7, 3, 3}, {95, 4, 5},
	} {
		h, ok := budgetSmall(z[0], z[1], z[2])
		if ok || h != nil {
			t.Fatalf("unexpected support for %v", z)
		}
	}
}

func TestMergeBudgetSmallLimits(t *testing.T) {
	// At maximum capacity every group within the w diagonal slots
	// has full degree. Only the w-1 binary connections are free.
	const b = 128
	x, y := 1, 2
	for w := 1; w <= 4; w++ {
		x, y = y, 2*y+(b-2)*x
		d := y - 2
		groups := (d - w) / (b - 1)
		fee := uint64(groups) * ((b*b*b-b)/6 - b + 1)
		budgetSmallTestWitness(t, d, b, w, fee)
	}

	// Largest batch considered in the width-four search. Do not
	// materialize the corresponding tree or multiply in signed int.
	const width = 1 << 14
	const count = 22 + 6*(width-2)
	q := smallCoverBatch{count, count * (width - 2)}
	expected := uint64(count) * ((width*width*width-width)/6 - width + 1)
	if q.expense() != expected || q.take() != width-2 {
		t.Fatal("large degree arithmetic")
	}
}
