package rankpack

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Compute the minimum number of holes directly for each integer capacity.
// A shortest simple path to a nonzero residue uses at most k-1 intervals,
// each contributing at most k-1 points. Check negative cycles separately.
func capacityTest(d []uint32, e uint64) bool {
	k := len(d) + 1
	b := int64(d[k-2]) + 1
	l := int64(e) + 1 + b - int64(k)
	dp := make([]int64, (k-1)*(k-1)+1)
	for s := 1; s < len(dp); s++ {
		dp[s] = 1 << 60
		for j := 1; j <= min(s, k-1); j++ {
			length := int64(d[j-1]) + 1
			if length == b {
				continue
			}
			holes := length - int64(j)
			if int64(k)*holes < l*int64(j) {
				return false
			}
			dp[s] = min(dp[s], dp[s-j]+holes)
		}
		if dp[s] < l*int64((s-1)/k)+int64(e) {
			return false
		}
	}
	return true
}

func TestGapResidues(t *testing.T) {
	r := rand.New(rand.NewPCG(1226, 65536))
	checked, improved := 0, 0
	for it := 0; it < 12000; it++ {
		k := 3 + r.IntN(18)
		d := make([]uint32, k-1)
		for j := range d {
			d[j] = uint32(j+1) + r.Uint32N(uint32(5*k))
		}
		slices.Sort(d)
		if it%9 == 0 {
			d[k-2] = ^uint32(0)
		}
		if it%17 == 0 {
			for i := range d {
				d[i] = uint32((1<<32 - 1) / uint64(k) * uint64(i+1))
			}
			d[k-2] = ^uint32(0)
		}
		w, ok := FirstGap(d)
		if !ok {
			continue
		}
		checked++
		got := residueCertificate(d, w.Skip)
		if got != capacityTest(d, w.Skip) {
			t.Fatalf("capacity mismatch d=%v e=%d got=%t", d, w.Skip, got)
		}
		_, fast := ConsecutiveGap(d, ^uint32(0))
		if fast && !got {
			t.Fatalf("density implies residue condition d=%v", d)
		}
		if !fast && got {
			improved++
			if improved <= 3 {
				t.Logf("extended to %v", d)
			}
			if period := uint64(k) + w.Skip + 2 + uint64(d[k-2]); w.Width+3*period < 1<<32 {
				checkWitness(t, d, w, 4)
			}
		}
	}
	if checked < 1000 || improved == 0 {
		t.Fatal("insufficient coverage")
	}
	t.Logf("%d residue checks, %d additional families", checked, improved)
}
