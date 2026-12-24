package blockdot

import (
	"math/rand/v2"
	"testing"
)

func TestInspect4MatchesActualStorage(t *testing.T) {
	rng := rand.New(rand.NewPCG(73317, 4224))
	for _, k := range []int{1, 2, 7, 12, 15, 16, 17, 127, 256, 1021, 2048, 2049, 4095, 4096, 4097, 8191, 8192, 8193, 16384, 16385, 131071} {
		for rep := range 8 {
			row := make([]int8, k+rep%4)[rep%4:]
			for j := range row {
				if rng.IntN(7) < rep {
					row[j] = int8(rng.Uint32()) | 1
				}
			}
			p := Inspect4(row, true)
			base := Inspect4(row, false)
			base.Patch = p.Patch
			if p != base || scalarNonzero(row) != p.Nonzero {
				t.Fatal(k, p, base)
			}
			if k <= pairEntries && p.Adjacent != portableNearCount(row, 1) ||
				k <= sliceSlots/2 && p.NearTwo != portableNearCount(row, 2) {
				t.Fatal(k, p)
			}
			if k > 2*sliceSlots {
				continue
			}
			for i, got := range []RowPrice{p.Ops, p.Small, p.Patch} {
				var w *Slice4
				var more []uint32
				if i == 2 {
					q, err := PackPatch4(row, 1, k, false, false)
					if err != nil {
						t.Fatal(err)
					}
					w, more = &q.Slice4, q.outside
				} else {
					var err error
					w, err = PackSlice4(row, 1, k, false, i == 1)
					if err != nil {
						t.Fatal(err)
					}
				}
				want := RowPrice{len(w.sparse), len(w.dense) / 2,
					scoreSegments(w.desc, more) - w.DenseSegments() + len(more)}
				if got != want {
					t.Fatal(k, i, got, want)
				}
			}
		}
	}
}
