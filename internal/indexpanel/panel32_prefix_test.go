//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPanel32Prefix(t *testing.T) {
	rng := rand.New(rand.NewPCG(64, 5))
	for k := 8; k <= 128; k += 8 {
		for start := 0; start < k; start++ {
			// Empty, sparse, saturated and unsaturated classes. Include
			// starts across each word boundary, even when k is not a word.
			for pass := range 4 {
				n := [4]int{13, 97, 705, 529}[pass]
				rows := make([]peelMask, n)
				var mask peelMask
				for i := range rows {
					for j := range k {
						bit := rng.Uint32() & 1
						if pass == 0 || pass == 1 && j%11 != 0 || pass == 3 && j%3 == 0 {
							continue
						}
						if bit != 0 {
							rows[i].set(j)
							mask.set(j)
						}
					}
				}
				original := slices.Clone(rows)
				a, x := peelTake(original, mask, k, start, true)
				b, y := panelTake(rows, mask, k, start)
				if !slices.Equal(a.code, b.code) || !slices.Equal(a.terms, b.terms) ||
					!slices.Equal(original, rows) || x != y {
					t.Fatalf("refinement k=%d start=%d pass=%d", k, start, pass)
				}
			}
		}
	}
}

func TestPanel32Rows(t *testing.T) {
	rng := rand.New(rand.NewPCG(64, 6))
	for _, k := range []int{8, 24, 96, 120, 128} {
		for off := range 4 {
			const m = 37
			a := make([]int8, m*k+off)[off:]
			for i := range a {
				a[i] = int8(rng.Uint32() & 1)
			}
			z := slices.Clone(a)
			x, p, e := peelRows(a, m, k)
			y, q, f := panelRows(a, m, k)
			if e != nil || f != nil || !slices.Equal(x, y) || p != q || !slices.Equal(z, a) {
				t.Fatal("rows", k, off)
			}
			for j := range k {
				i := (j*31)%m*k + j
				v := a[i]
				a[i] = int8(2 + j%252)
				if _, _, e = panelRows(a, m, k); e != ErrShape {
					t.Fatal("invalid coefficient", k, i)
				}
				a[i] = v
			}
		}
	}
	if _, _, err := panelRows(nil, 1, 128); err != ErrShape {
		t.Fatal("short input")
	}
}

func checkPrefixPlans(t *testing.T, a []int8, m, k, start int, want *MendWalshPlan) {
	t.Helper()
	for _, packed := range []bool{false, true} {
		got, e := PackPanelPrefix(a, m, k, start, packed, true)
		if e != nil || got.Transformed() != want.Transformed() || !slices.Equal(got.data, want.data) ||
			!got.Transformed() && !slices.Equal(got.ordinary.data, want.ordinary.data) {
			t.Fatal("full plan mismatch", m, k, start, packed, e)
		}
	}
	got, e := PackPanelPrefix(a, m, k, start, true, false)
	small, f := PackPeel(a, m, k, start, true)
	if e != nil || f != nil || got.Transformed() || !slices.Equal(got.ordinary.data, small.data) {
		t.Fatal("small table plan", m, k, start, e, f)
	}
}
