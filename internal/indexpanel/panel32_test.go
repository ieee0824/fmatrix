//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"testing"
)

func TestPanel32Transpose(t *testing.T) {
	for i := range 32 {
		for j := range 32 {
			var row, col [32]uint32
			row[i] = 1 << j
			col[j] = 1 << i
			panelTranspose(&row)
			if row != col {
				t.Fatalf("unit %d/%d", i, j)
			}
		}
	}
}

func TestPanel32Columns(t *testing.T) {
	rng := rand.New(rand.NewPCG(64, 1))
	for n := 1; n <= 256; n++ {
		rows := make([]peelMask, n)
		for i := range rows {
			rows[i] = peelMask{rng.Uint32(), 0, rng.Uint32(), 0}
			if i%64 < 32 {
				rows[i][3] = rng.Uint32()
			}
		}
		var p mendPanel
		for _, j := range []int{0, 1, 3, 2, 3, 0} {
			got := p.load(rows, j)
			var want mendPanel
			for k := range 32 {
				for i, r := range rows {
					want[k][i>>5] |= r.bit(j*32+k) << (i & 31)
				}
			}
			if p != want || got != (want != mendPanel{}) {
				t.Fatalf("rows=%d word=%d", n, j)
			}
		}
	}
}
