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

func TestEmpty4Edges(t *testing.T) {
	for _, n := range []int{0, 1, 3, 31, 32, 33, 127, 128, 129, 255, 300} {
		for off := range 4 {
			x := make([]int8, off+n+1)
			x[off+n] = 97
			a := x[off : off+n : off+n]
			if !Empty4(a) {
				t.Fatal("nonempty", n, off)
			}
			for j := range a {
				a[j] = -128
				if Empty4(a) {
					t.Fatal("empty", n, off, j)
				}
				a[j] = 0
			}
		}
	}
}

func TestSample4OnlyEstimates(t *testing.T) {
	var recent [2]Profile4
	a, b := make([]int8, 128), make([]int8, 128)
	for j := range 32 {
		a[j], b[4*j] = 1, -1
	}
	dense := Sample4(a, false, &recent)
	approx := Sample4(b, false, &recent)
	exact := Inspect4(b, false)
	if dense != approx || approx == exact || approx.Nonzero != exact.Nonzero {
		t.Fatal(dense, approx, exact)
	}
	p := Sample4(b, true, &recent)
	if p.Pairs != exact.Pairs || p.Adjacent != exact.Adjacent || p.Ops != exact.Ops {
		t.Fatal(p)
	}
}
