package blockdot

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMinimumNearRecords(t *testing.T) {
	const width = 16
	a := make([]int8, width)
	for r, want := range map[int]int{1: 356807, 2: 310293, 3: 292436, 4: 284785, 8: 278784, 15: 278528} {
		dp := make([]int, 1<<width)
		total := 0
		for mask := 1; mask < len(dp); mask++ {
			first := bits.TrailingZeros(uint(mask))
			rest := mask & (mask - 1)
			best := dp[rest] + 1
			for j := first + 1; j <= min(width-1, first+r); j++ {
				if rest&(1<<j) != 0 {
					best = min(best, dp[rest^(1<<j)]+1)
				}
			}
			dp[mask] = best
			total += best
			for i := range a {
				a[i] = int8(mask >> i & 1)
			}
			if got := nearCount(a, r); got != best {
				t.Fatal(r, mask, got, best)
			}
		}
		if total != want {
			t.Fatal("ARM preflight count", r, total, want)
		}
	}
}

func TestNear(t *testing.T) {
	rng := rand.New(rand.NewPCG(92735, 70945))
	const m = 6
	for _, r := range []int{1, 2, 3, 4, 8, 16} {
		limit := pairEntries / r
		for _, k := range []int{1, 3, 7, 8, 9, 15, 31, 64, 65, 784, limit - 1, limit, limit + 1, 2*limit + 7, 131071} {
			x := make([]int8, k)
			a := make([]int8, k*m)
			for j := range x {
				x[j] = int8(rng.Uint32())
			}
			want := make([]int32, m)
			for i := range a {
				row, j := i/k, i%k
				if row == 0 || row == 1 && j != k-1 || row >= 3 && rng.IntN(row*2) != 0 {
					continue
				}
				a[i] = int8(rng.Uint32())
				want[row] += int32(a[i]) * int32(x[j])
			}
			q, err := PackNear(a, m, k, r)
			if err != nil || q.WorkLen() != r*k || q.Bytes() != 4*(q.Records()+m*((k+limit-1)/limit)) {
				t.Fatal(k, r, err)
			}
			clear(a)
			dst := make([]int32, m+1)
			dst[m] = 17
			buf := make([]uint32, k*r+1)
			for i := range buf {
				buf[i] = 0xcccccccc
			}
			if q.Right(x, buf) != nil || q.Mul(dst[:m], buf) != nil || !slices.Equal(dst[:m], want) ||
				dst[m] != 17 || buf[len(buf)-1] != 0xcccccccc {
				t.Fatal(k, r, dst, want)
			}
			if q.Right(x[1:], buf) != ErrShape || q.Right(x, buf[2:]) != ErrShape ||
				q.Mul(dst, buf) != ErrShape || q.Mul(dst[:m], buf[2:]) != ErrShape {
				t.Fatal("shape")
			}
			if k == 784 && testing.AllocsPerRun(6, func() { q.Right(x, buf); q.Mul(dst[:m], buf) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
}

func TestNearDomain(t *testing.T) {
	for _, r := range []int{-1, 0, pairEntries + 1} {
		if _, err := PackNear([]int8{1}, 1, 1, r); err != ErrShape {
			t.Fatal("radius")
		}
	}
	a := make([]int8, 131071)
	z, err := PackNear(a, 1, len(a), 3)
	out := []int32{-3}
	if err != nil || z.WorkLen() != 0 || z.Right(a, nil) != nil || z.Mul(out, nil) != nil || out[0] != 0 {
		t.Fatal("zero")
	}
	for i := range a {
		a[i] = -128
	}
	q, err := PackNear(a, 1, len(a), 4)
	buf := make([]uint32, q.WorkLen())
	if err != nil || q.Right(a, buf) != nil || q.Mul(out, buf) != nil || out[0] != 128*128*131071 {
		t.Fatal("overflow", err, out)
	}
}
