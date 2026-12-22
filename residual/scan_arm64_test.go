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
	for adjacent := range 2 {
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

func TestRowMasks(t *testing.T) {
	var x, y [195]float32
	var buf [5]uint64
	for repeat := range 2 {
		for pattern := range 1 << 16 {
			clear(x[:])
			clear(buf[:])
			var want uint64
			for group := range 4 {
				v := uint64((pattern + group*73) & 65535)
				want |= v << (group * 16)
				for bit := range 16 {
					x[65+16*group+bit] = math.Float32frombits(uint32((v>>bit)&1) << 31)
				}
			}
			rowMasks(&buf[1], &x[1], &y[2], 192, repeat)
			if buf != [5]uint64{0, ^uint64(0), ^want, ^uint64(0), 0} {
				t.Fatalf("pattern %04x repeat %d got %x want %x", pattern, repeat, buf, ^want)
			}
		}
	}
	rng := rand.New(rand.NewPCG(187, 3274))
	for _, n := range []int{64, 65, 117, 2047, 2048, 2049, 2112, 4199} {
		for repeat := range 2 {
			v := make([]float32, n+8)
			x, y := v[3:n+3], make([]float32, n)
			const base float32 = 1.25
			for i := range x {
				y[i] = base
				if repeat == 0 {
					y[i] = float32(rng.IntN(10) - 5)
				}
				x[i] = y[i]
				if rng.IntN(4) != 0 {
					x[i] -= 2.5
				}
			}
			var got, want centerScan
			got.limit, want.limit = int64(n), int64(n)
			for i, v := range x {
				if v != y[i] {
					want.change(i, v, y[i])
				}
			}
			if repeat != 0 {
				y = nil
			}
			if !got.row(x, y, base) || !slices.Equal(got.data, want.data) {
				t.Fatal(n, repeat)
			}
		}
	}
}
