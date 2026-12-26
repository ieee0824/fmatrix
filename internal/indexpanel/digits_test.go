//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Exercise all group-local masks and every parity of the signed groups.
// The reference uses the same builder, so compare the complete work area
// as well as computing the expected result from the original positions.
func TestNativeDigits(t *testing.T) {
	for _, n := range []int{28, 32} {
		rng := rand.New(rand.NewPCG(uint64(n), 612))
		cols := allUnionIndices(t, n)
		m := len(cols) / 16
		for g := 3; g <= 5; g++ {
			for mode := Pivot6; mode <= Half6; mode++ {
				plain, err := PackPivot(cols, m, 128, 16, g, mode)
				if err != nil {
					t.Fatal(err)
				}
				p, err := PackNativeDigits(cols, m, 128, 16, g, mode)
				if err != nil || !slices.Equal(p.mask.words, plain.mask.words) || !slices.Equal(p.mask.positions, plain.mask.positions) || p.Bytes() != plain.Bytes() || p.WorkLen4() != plain.WorkLen4() {
					t.Fatal("changed layout", g, n, mode, err)
				}
				checkLocalInvalid(t, p, m)
				x := make([]int8, 513)[1:]
				out := make([]int32, m*4+1)[1:]
				ref := make([]int32, m*4)
				w := make([]uint32, p.WorkLen4()+1)[1:]
				z := make([]uint32, len(w))
				for mask := -5; mask < 1<<(g-1); mask++ {
					for i := range x {
						x[i] = int8(rng.Uint32())
						if mask < 0 && mask >= -4 {
							if mask == -1 || (mask == -3 || mask == -4) && (i/4 == 4*(n-1)) == (mask == -3) {
								x[i] = -128
							} else {
								x[i] = 127
							}
						}
					}
					if mask >= 0 {
						start := 0
						for j := 0; j < g-1; j++ {
							total := 0
							width := (n + j) / g
							for k := 0; k < width; k++ {
								total += int(x[(start+k)*16]) - int(x[(n-1)*16])
							}
							x[start*16] ^= int8((total ^ (mask >> j)) & 1)
							start += width
						}
					}
					for i := range w {
						w[i] = rng.Uint32()
						z[i] = ^w[i]
					}
					if plain.Mul4(ref, x, z) != nil || p.Mul4(out, x, w) != nil || !slices.Equal(ref, out) || !slices.Equal(w, z) {
						t.Fatal("different result or work bytes", n, g, mode, mask)
					}
					for i := range m {
						var want [4]int32
						for _, v := range cols[i*16 : (i+1)*16] {
							for c := range 4 {
								want[c] += int32(x[4*int(v)+c])
							}
						}
						if !slices.Equal(out[i*4:i*4+4], want[:]) {
							t.Fatal(n, g, mode, mask, i)
						}
					}
				}
				if testing.AllocsPerRun(5, func() {
					if p.Mul4(out, x, w) != nil {
						panic("bad shape")
					}
				}) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
}

func TestNativeDigitsCount(t *testing.T) {
	for _, n := range []int{28, 32} {
		for g := 3; g <= 5; g++ {
			var scale uint64
			var signs uint32
			end := 0
			for j := 0; j < g-1; j++ {
				end += (n + j) / g
				signs |= 1 << (end - 1)
				scale += 1 << (33 - end)
			}
			for s := signs; ; s = (s - 1) & signs {
				if int((uint64(s)*scale>>32)&7) != bits.OnesCount32(s) {
					t.Fatal(n, g, s)
				}
				if s == 0 {
					break
				}
			}
		}
	}
}

func TestNativeDigitsErrors(t *testing.T) {
	cols := streamTestColumns(28, 3)
	for _, p := range []struct {
		n, d, g int
		mode    PivotMode
	}{
		{28, 16, 3, Pivot8}, {28, 15, 3, Pivot6}, {27, 16, 3, Half6}, {28, 16, 2, Pivot6},
	} {
		if _, err := PackNativeDigits(streamTestColumns(p.n, 3), 3, 128, p.d, p.g, p.mode); err != ErrShape {
			t.Fatal(p)
		}
	}
	if _, err := PackNativeDigits(cols[:len(cols)-1], 3, 128, 16, 4, Pivot6); err != ErrShape {
		t.Fatal("short")
	}
}
