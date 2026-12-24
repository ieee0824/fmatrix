package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/colpair"
)

// Check that setting the table displacement during emission gives the
// identical word sequence to emitting the smaller index and widening it.
// Use the same segment boundaries, even at the last addressable slot.
func TestPanelAddressEmission(t *testing.T) {
	rnd := rand.New(rand.NewPCG(0x154, 864))
	for _, k := range []int{1, 2, 3, 7, 8, 9, 15, 16, 17, 101, 2047, 2048, 4095, 4096, 8191, 8192} {
		for unaligned := range 4 {
			src := make([]int8, k+unaligned)[unaligned:]
			for i := range src {
				if rnd.IntN(4) != 0 {
					src[i] = int8(rnd.Uint32())
				}
			}
			src[k-1] = -1
			ref, got := make([]uint32, k+1), make([]uint32, k+1)
			n := scalarEmit(ref, src, 0, rawCSRShift)
			if m := emitCSR(got, src, panelCSRShift); m != n {
				t.Fatal("CSR length", k, m, n)
			}
			checkShift(t, ref, got, 3)
			for r := 1; r <= 2 && k*r <= 4096; r++ {
				clear(ref)
				clear(got)
				nt := portableNearCount(src, r)
				portableNearEmit(ref, src, r, rawPairShift)
				nearEmit(got[:nt], src, r, panelPairShift)
				checkShift(t, ref, got, 2)
			}
			clear(ref)
			clear(got)
			plan, err := PackShared(src, 1, k, colpair.Adjacent)
			if err != nil {
				t.Fatal(err)
			}
			n = scalarShared(ref, src, plan.pairs, 0, rawPairShift)
			if m := emitShared(got, src, plan.pairs, panelPairShift); m != n {
				t.Fatal("pair length", k, m, n)
			}
			checkShift(t, ref, got, 2)
		}
	}
}
func checkShift(t *testing.T, ref, got []uint32, extra uint) {
	t.Helper()
	for j, w := range ref {
		ref[j] = w&65535 | ((w & 0xffff0000) << extra)
	}
	if !slices.Equal(ref, got) {
		t.Fatalf("mismatched slot shift %d, width %d", extra, len(ref)-1)
	}
}
