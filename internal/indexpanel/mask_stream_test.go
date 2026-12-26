//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func streamTestColumns(n, m int) []byte {
	rng := rand.New(rand.NewPCG(uint64(n), uint64(m)))
	cols := make([]byte, 16*m)
	for i := range m {
		row := cols[i*16 : (i+1)*16]
		for j, x := range rng.Perm(n)[:16] {
			if i < 2 {
				x = (j + 16*i) % n
			}
			row[j] = byte(4*x + 3)
		}
		slices.Sort(row)
	}
	return cols
}

func TestMaskStreamRoundTrip(t *testing.T) {
	for _, n := range []int{28, 32} {
		for _, m := range []int{2, 3, 7, 8, 9, 15, 16, 17, 31, 32, 33, 63, 64, 65, 513, 1031} {
			cols := streamTestColumns(n, m)
			for _, compact := range []bool{false, true} {
				width := 32
				if compact {
					width = n - 1
				}
				for g := 3; g <= 5; g++ {
					p, err := PackMaskStream(cols, m, 128, 16, g, compact)
					if err != nil || p.Bytes() != (m*width+7)/8+n || len(p.data) != cap(p.data) || len(p.tables.mask.words) != 0 {
						t.Fatal("layout", n, m, g, err)
					}
					for i := range m {
						var want uint32
						for _, x := range cols[i*16 : (i+1)*16] {
							if int(x/4) != n-1 {
								want |= 1 << (x / 4)
							}
						}
						if v := p.word(i); v != want || bits.OnesCount32(v) < 15 {
							t.Fatal(n, m, g, i, want, v)
						}
					}
					checkLocalProduct(t, "mask stream", p, cols, m)
					checkLocalInvalid(t, p, m)
					b, w, out := windowRight(44), make([]uint32, p.WorkLen4()), make([]int32, 4*m)
					if m == 513 && testing.AllocsPerRun(4, func() {
						if p.Mul4(out, b, w) != nil {
							panic("shape")
						}
					}) != 0 {
						t.Fatal("allocation")
					}
				}
			}
		}
	}
}

func TestMaskStreamAllIndices(t *testing.T) {
	for _, n := range []int{28, 32} {
		original := allUnionIndices(t, n)
		// Match the non-contiguous column map of streamTestColumns.
		for i := range original {
			original[i] += 3
		}
		for off := range 8 {
			cols := append(streamTestColumns(n, 8+off), original...)
			for g := 3; g <= 5; g++ {
				for _, compact := range []bool{false, true} {
					p, err := PackMaskStream(cols, len(cols)/16, 128, 16, g, compact)
					if err != nil {
						t.Fatal(err)
					}
					checkLocalProduct(t, "every mask", p, cols, n+off)
				}
			}
		}
	}
}

func TestMaskStreamErrors(t *testing.T) {
	if (*MaskStream)(nil).Mul4(nil, nil, nil) != ErrShape || (&MaskStream{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	for _, n := range []int{16, 27, 29, 30, 31} {
		if _, err := PackMaskStream(streamTestColumns(n, 2), 2, 128, 16, 3, true); err != ErrShape {
			t.Fatal(n)
		}
	}
	cols := streamTestColumns(28, 2)
	for _, g := range []int{1, 2, 6} {
		if _, err := PackMaskStream(cols, 2, 128, 16, g, true); err != ErrShape {
			t.Fatal(g)
		}
	}
	for _, d := range []int{0, 8, 15} {
		if _, err := PackMaskStream(cols, 2, 128, d, 4, true); err != ErrShape {
			t.Fatal(d)
		}
	}
}
