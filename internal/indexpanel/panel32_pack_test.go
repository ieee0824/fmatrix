//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Include rank failures, wraparound on partial panels, zero tiles,
// missing pivots, equivalent table slots and all correction signs.
func TestPanel32Discovery(t *testing.T) {
	rng := rand.New(rand.NewPCG(64, 3))
	for k := 8; k <= 128; k += 8 {
		for start := 0; start < k; start++ {
			n := 1 + rng.IntN(256)
			z := make([]peelMask, n)
			rank := rng.IntN(11)
			for i := range z {
				for j := range k {
					if j&7 == 5 {
						continue
					}
					l := uint((j + 1) * 13 & ((1 << rank) - 1))
					u := uint(i) & l
					u ^= u >> 4
					u ^= u >> 2
					u ^= u >> 1
					if u&1 != 0 {
						z[i].set(j)
					}
				}
			}
			for j := range k {
				for nflip := rng.IntN(3); nflip > 0; nflip-- {
					z[rng.IntN(n)][j>>5] ^= 1 << (j & 31)
				}
			}
			var a mendPart
			accepted := a.discoverAt(z, k, start)
			for _, fold := range []bool{false, true} {
				var b mendPart
				if b.discoverPanel(z, k, start, fold) != accepted || accepted && a != b {
					t.Fatalf("dictionary n=%d rank=%d k=%d start=%d fold=%t", n, rank, k, start, fold)
				}
			}
		}
	}
}

func TestPanel32Full(t *testing.T) {
	rng := rand.New(rand.NewPCG(64, 4))
	success, rejected := 0, 0
	for _, k := range []int{8, 16, 24, 56, 72, 120, 128} {
		for _, m := range []int{1, 33, 257, 1021, 1023} {
			for _, start := range []int{0, 5, k - 1} {
				a := make([]int8, m*k)
				for i := range a {
					a[i] = int8(rng.Uint32() & 1)
				}
				// Independent dictionaries on the first and second halves.
				// Include every axis point and then mixed rows. Mutating a
				// later parity bit forces both signs of exact correction.
				structured := m == 1023 && k >= 16
				if structured {
					for i := range m {
						x, y := i%256, (i*127+63)%256
						if i < 256 {
							x, y = i, 0
						} else if i < 511 {
							x, y = 0, i-255
						}
						for side, u := range [2]int{x, y} {
							for j := range k / 2 {
								label := (37*j + 3 + 2*side) & 255
								if j < 8 {
									label = 1 << j
								}
								v := bits.OnesCount(uint(label&u)) & 1
								if j >= 8 && (u == 1 || u == 2) {
									v ^= 1
								}
								a[i*k+(start+side*(k/2)+j)%k] = int8(v)
							}
						}
					}
				}
				want, err := PackMendWalsh(a, m, k, start)
				if err != nil {
					t.Fatal(err)
				}
				checkPrefixPlans(t, a, m, k, start, want)
				if structured && !want.Transformed() {
					t.Fatal("missed structured case", k, start)
				}
				if want.Transformed() {
					success++
				} else {
					rejected++
				}
				for _, fold := range []bool{false, true} {
					got, e := PackPanel32(a, m, k, start, fold)
					if e != nil || got.Transformed() != want.Transformed() ||
						!slices.Equal(got.data, want.data) || !got.Transformed() && !slices.Equal(got.ordinary.data, want.ordinary.data) {
						t.Fatal("plan", m, k, start, fold, e)
					}
					b := make([]int8, 4*k)
					for i := range b {
						b[i] = int8(i*41 + 128)
					}
					out := make([]int32, 4*m)
					if got.Mul4(out, b, make([]uint32, got.WorkLen4())) != nil || !slices.Equal(out, reference(a, b, m, k)) {
						t.Fatal("product", m, k, start, fold)
					}
				}
			}
		}
	}
	if success == 0 || rejected == 0 {
		t.Fatal(success, rejected)
	}
	for _, start := range []int{-1, 8} {
		if _, err := PackPanel32(make([]int8, 8), 1, 8, start, true); err != ErrShape {
			t.Fatal("start", start)
		}
	}
}
