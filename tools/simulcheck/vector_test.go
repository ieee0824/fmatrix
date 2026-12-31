//go:build goexperiment.simd

package main

import (
	"math"
	"simd"
	"testing"

	"fmatrix/internal/single"
)

func TestVectorRead(t *testing.T) {
	w := simd.Int32s{}.Len()
	t.Logf("%d lanes", w)
	n := 17*w + 3
	buf := make([]float32, n+1)
	direct, lo, hi := make([]int32, n+1), make([]int32, n+1), make([]int32, n+1)
	first, second := make([]float32, n+1), make([]float32, n+1)
	for size := 0; size <= n; size++ {
		for mark := -1; mark < size; mark++ {
			for _, mid := range []int{-383, -257, -256, -129, -128, 0, 127, 128, 255, 256, 383} {
				for j := range size {
					x := j%255 - 127 + ((j*97%255 - 127) << 17)
					if j == mark {
						x += mid << 8
					}
					buf[j] = float32(x)
				}
				lo[size], hi[size], direct[size], first[size], second[size] = 999, 999, 999, 999, 999
				vectorInts(direct, buf[:size])
				a := vectorRead(lo, hi, buf[:size])
				b := vectorReadFloat(first, second, buf[:size])
				if a != b || a != (mark >= 0 && (mid < -128 || mid >= 128)) {
					t.Fatal("flag", size, mark, mid, a, b)
				}
				if lo[size] != 999 || hi[size] != 999 || direct[size] != 999 || first[size] != 999 || second[size] != 999 {
					t.Fatal("overrun", size)
				}
				for j := range size {
					x := int32(buf[j])
					if direct[j] != x || lo[j] != int32(int8(x)) || hi[j] != int32(math.RoundToEven(float64(x)/131072)) || first[j] != float32(lo[j]) || second[j] != float32(hi[j]) {
						t.Fatal(size, mark, mid, j, x, lo[j], hi[j])
					}
				}
			}
		}
	}
}

func TestVectorProducts(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	a, b := inputs(128, 128)
	preparedVector(a, b, 128)
	for _, c := range layoutCases {
		for _, m := range makeVectorMethods(c) {
			if a := testing.AllocsPerRun(1, m.Run); a != 0 {
				t.Fatal(c, m.Name, a)
			}
		}
	}
}

// Check the complete non-tied low-byte range, all residues of the
// middle digit and all high candidates through +/-127. Grouping by
// residue makes the expected result of the matrix-wide OR known.
func TestVectorResidues(t *testing.T) {
	const side = 255
	const size = side * side
	x := make([]float32, size)
	a, b := make([]int32, size), make([]int32, size)
	f, g := make([]float32, size), make([]float32, size)
	for m := -256; m < 256; m++ {
		for i := range x {
			x[i] = float32(((i/side - 127) << 17) + (m << 8) + (i%side - 127))
		}
		mark := m < -128 || m >= 128
		if vectorRead(a, b, x) != mark || vectorReadFloat(f, g, x) != mark {
			t.Fatal("residue", m)
		}
		for i, v := range x {
			lo, hi := int32(i%side-127), int32(math.RoundToEven(float64(v)/131072))
			if a[i] != lo || b[i] != hi || f[i] != float32(lo) || g[i] != float32(hi) {
				t.Fatal(m, i, v, lo, hi, a[i], b[i], f[i], g[i])
			}
		}
	}
}

// Isolated conversion costs for development only. Full time claims
// come from the balanced schedules including all matrix products.
func BenchmarkConversions(b *testing.B) {
	const n = 128 * 128
	src := make([]float32, n)
	for j := range src {
		src[j] = float32((j*37)%255 - 127 + ((j*451%255 - 127) << 17))
	}
	x, y := make([]int32, n), make([]int32, n)
	f, g := make([]float32, n), make([]float32, n)
	b.Run("two", func(b *testing.B) {
		for b.Loop() {
			vectorInts(x, src)
			vectorInts(y, src)
		}
	})
	b.Run("shift", func(b *testing.B) {
		for b.Loop() {
			vectorRead(x, y, src)
		}
	})
	b.Run("shiftfp", func(b *testing.B) {
		for b.Loop() {
			vectorReadFloat(f, g, src)
		}
	})
}
