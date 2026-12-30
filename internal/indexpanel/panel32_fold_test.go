//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func checkPanelFit(t *testing.T, b *panelBasis, x walshBits) {
	var ref mendBasis
	ref.walshBasis = b.walshBasis
	ac, ae, aok := ref.near(x)
	bc, be, bok := b.nearFold(x)
	if ac != bc || ae != be || aok != bok {
		t.Fatalf("rank %d x %x: want %d %x %t, got %d %x %t", b.n, x, ac, ae, aok, bc, be, bok)
	}
	if ref.ready == ref.n && (b.ready != b.n || b.dual != ref.dual || b.labelAt != ref.labelAt) {
		t.Fatal("dual mismatch", b.n)
	}
}

func TestPanel32Fold(t *testing.T) {
	for i := range 256 {
		var x walshBits
		x[i>>5] = 1 << (i & 31)
		if bits.OnesCount32(panelFold(&x)) != 1 {
			t.Fatal(i)
		}
	}
	// Fold cancels, but the four-bit candidate must remain a miss.
	var b panelBasis
	b.label(walshBits{1})
	x := walshBits{6, 3}
	if panelFold(&x) != 0 {
		t.Fatal("collision construction")
	}
	checkPanelFit(t, &b, x)
	if _, _, ok := b.nearFold(x); ok {
		t.Fatal("accepted a colliding signature")
	}
}

func TestPanel32Exhaustive(t *testing.T) {
	for m := 0; m < 1<<16; m++ {
		var b panelBasis
		for j := range 4 {
			b.label(walshBits{uint32(m>>(4*j)) & 15})
		}
		for x := range 16 {
			checkPanelFit(t, &b, walshBits{uint32(x)})
		}
	}
}

func TestPanel32PivotErrors(t *testing.T) {
	rng := rand.New(rand.NewPCG(64, 2))
	for trial := range 200 {
		var b panelBasis
		for rank := 0; rank <= 8; rank++ {
			for turn := range 12 {
				var x walshBits
				for j := 0; j < rank; j++ {
					if rng.Uint32()&1 != 0 {
						x = mendXor(x, b.rows[j])
					}
				}
				for i := 0; i < turn%5; i++ {
					k := rng.IntN(256)
					if rank != 0 && i < 2 && turn%2 == 0 {
						k = b.pivot[rng.IntN(rank)]
					}
					x[k>>5] ^= 1 << (k & 31)
				}
				checkPanelFit(t, &b, x)
			}
			if rank == 8 {
				break
			}
			for b.n == rank {
				var x walshBits
				for j := range x {
					x[j] = rng.Uint32()
					if trial%2 == 0 {
						x[j] &= rng.Uint32() & rng.Uint32() & rng.Uint32()
					}
				}
				b.label(x)
			}
		}
	}
}
