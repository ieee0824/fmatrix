package corner

import "testing"

// For length <= 6, explicitly form the matrix of intersection lengths.
// Each nonzero constant interval gets its own row or column even if the
// same level recurs later. This oracle does not depend on event order.
const maxRankTest = 6

type lengths [maxRankTest][maxRankTest]int64

func overlapMatrix(x, y []int32) (lengths, int, int, int) {
	var h lengths
	r, c, edges := 0, 0, 0
	for i, v := range x {
		if v != 0 && (i == 0 || x[i-1] != v) {
			r++
		}
		if y[i] != 0 && (i == 0 || y[i-1] != y[i]) {
			c++
		}
		if v != 0 && y[i] != 0 {
			if h[r-1][c-1] == 0 {
				edges++
			}
			h[r-1][c-1]++
		}
	}
	return h, r, c, edges
}

// Independent exact elimination. The sum of all entries is at most 6,
// so even the unnormalized products in these small tests fit int64.
func smallRank(h lengths, r, c int) int {
	rank := 0
	for j := 0; j < c && rank < r; j++ {
		pivot := rank
		for pivot < r && h[pivot][j] == 0 {
			pivot++
		}
		if pivot == r {
			continue
		}
		h[rank], h[pivot] = h[pivot], h[rank]
		for i := rank + 1; i < r; i++ {
			if h[i][j] == 0 {
				continue
			}
			for l := j + 1; l < c; l++ {
				h[i][l] = h[rank][j]*h[i][l] - h[i][j]*h[rank][l]
			}
		}
		rank++
	}
	return rank
}

func matching(h *lengths, r, c, used int) int {
	if r == 0 {
		return 0
	}
	best := matching(h, r-1, c, used)
	for j := range c {
		if h[r-1][j] != 0 && used&(1<<j) == 0 {
			best = max(best, 1+matching(h, r-1, c, used|1<<j))
		}
	}
	return best
}

func TestSwitchRankBound(t *testing.T) {
	var pairs, lowTight, highTight, edgeTight int
	for k, q := 1, 3; k <= maxRankTest; k, q = k+1, q*3 {
		signals := make([][maxRankTest]int32, q)
		for i := range q {
			for v, j := i, 0; j < k; j, v = j+1, v/3 {
				signals[i][j] = int32(v%3) - 1
			}
		}
		for _, a := range signals {
			for _, b := range signals {
				x, y := a[:k], b[:k]
				h, r, c, edges := overlapMatrix(x, y)
				rank := smallRank(h, r, c)
				u, v := switchOracle(x, y)
				if rank != matching(&h, r, c, 0) || v > u || rank > 0 && uint64(rank+1) > u || u > uint64(4*rank) || u > uint64(3*edges) {
					t.Fatal("bound", x, y, rank, u, v, edges)
				}
				pairs++
				if u > 0 && u == uint64(rank+1) {
					lowTight++
				}
				if u > 0 && u == uint64(4*rank) {
					highTight++
				}
				if u > 0 && u == uint64(3*edges) {
					edgeTight++
				}
			}
		}
	}
	t.Logf("pairs=%d U=rank+1 %d U=4rank %d U=3edges %d", pairs, lowTight, highTight, edgeTight)
	if lowTight == 0 || highTight == 0 || edgeTight == 0 {
		t.Fatal("missing equality case")
	}
}

func TestSwitchVisitsCanVanish(t *testing.T) {
	// The lower bound concerns structural switches, not terms actually
	// needed for fixed coefficients after prefix cancellations.
	x, y := []int32{1, 1, 1, 1}, []int32{1, -1, 0, 0}
	a, _ := Pack(x, 1, len(x))
	b, _ := Pack(y, len(y), 1)
	p, err := PrepareSwitches(a, b)
	u, used := switchOracle(x, y)
	h, r, c, e := overlapMatrix(x, y)
	if err != nil || u != 2 || used != 0 || p.Visits() != 0 || e != 2 || smallRank(h, r, c) != 1 {
		t.Fatal("cancellation", err, u, used, e)
	}
	verifySwitches(t, a, b, 1, 4, 1, []int64{0})
}
