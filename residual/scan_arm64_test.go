//go:build !purego

package residual

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestChangeMask(t *testing.T) {
	// Every configuration of changed lanes, including a run returning
	// to the initial value on any later lane. Use signed zeros so a
	// floating-point comparison would fail to detect the changes.
	x, y := make([]float32, 50), make([]float32, 50)
	for adjacent := range 3 {
		for pattern := 0; pattern < 1<<16; pattern++ {
			clear(x)
			b := uint32(0)
			want := uint64(0)
			for lane := range 16 {
				bit := uint32((pattern >> lane) & 1)
				want |= uint64(bit) * 15 << (4 * lane)
				if adjacent == 1 {
					b ^= bit
				} else {
					b = bit
				}
				x[lane+33] = math.Float32frombits(b << 31)
			}
			pred := y
			if adjacent == 1 {
				pred = x
			}
			skip, mask := changed16(&x[1], &pred[0], 48, adjacent)
			if mask != want || pattern == 0 && skip != 48 || pattern != 0 && skip != 32 {
				t.Fatalf("adjacent=%d pattern=%04x skip=%d mask=%016x want=%016x", adjacent, pattern, skip, mask, want)
			}
		}
	}
}

func TestScanAlignment(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 9887))
	for adjacent := range 2 {
		for n := 1; n <= 341; n++ {
			start := rng.IntN(31) + 1
			x := make([]float32, start+n+1)
			y := make([]float32, n)
			for i := range x {
				if i > 0 && rng.IntN(6) != 0 {
					x[i] = x[i-1]
				} else {
					x[i] = float32(rng.IntN(11) - 5)
				}
			}
			a := x[start : start+n]
			guard := x[start+n]
			if adjacent == 1 {
				y = x[start-1 : start+n-1]
			} else {
				copy(y, a)
				for j := range n {
					if rng.IntN(11) == 0 {
						y[j]++
					}
				}
			}
			var got, want side
			if !got.differences(a, y, adjacent, int64(n)) {
				t.Fatal(n, "rejected")
			}
			for j, v := range a {
				want.change(j+adjacent, v, y[j], int64(n))
			}
			if !slices.Equal(got.index, want.index) || !slices.Equal(got.value, want.value) || x[start+n] != guard {
				t.Fatal(n, "changed entries")
			}
		}
	}
}
