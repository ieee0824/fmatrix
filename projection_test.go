package fmatrix

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestProjectionRepresentations(t *testing.T) {
	rng := rand.New(rand.NewPCG(407, 413))
	const m = 48
	for _, k := range []int{32, 96, 320, 4096} {
		w := make([]float32, m*k)
		x := make([]float32, k)
		for i := k + 32; i < len(w); i++ {
			w[i] = rng.Float32() - .48
		}
		for i := range x {
			x[i] = rng.Float32() - .5
		}
		for _, layout := range []ProjectionLayout{FP32x8, FP32x16, Q8Row, Q8Pair, Q4Row, Q4Pair, Q4Pair32, Q8Pair32} {
			p, ok := PackProjection(w, m, k, layout)
			if !ok || p.Rows() != m || p.Depth() != k {
				t.Fatal(layout, k)
			}
			bits, span := 32, k
			switch layout {
			case Q8Row, Q8Pair, Q8Pair32:
				bits = 8
			case Q4Row, Q4Pair, Q4Pair32:
				bits = 4
			}
			if layout == Q8Pair32 || layout == Q4Pair32 {
				span = 32
			}
			size := m * k * bits / 8
			if bits != 32 {
				size += 4 * m * k / span
			}
			if p.Bits() != bits || p.Bytes() != size || len(p.AppendTo([]byte{0xaa})) != size+1 {
				t.Fatal("size", layout, k)
			}
			y := make([]float32, m)
			scratch := make([]int8, k)
			row := make([]float32, k)
			if !p.MulVec(y, x, scratch) {
				t.Fatal(layout)
			}
			var xmax float32
			for _, v := range x {
				xmax = max(xmax, float32(math.Abs(float64(v))))
			}
			for i, v := range y {
				if !p.Row(row, i) {
					t.Fatal("row")
				}
				var want float32
				for g := 0; g < k; g += span {
					var peak float32
					for _, a := range w[i*k+g : i*k+g+span] {
						peak = max(peak, a, -a)
					}
					var d int
					div := float32(7)
					if bits == 8 {
						div = 127
					}
					for j := g; j < g+span; j++ {
						a := w[i*k+j]
						if bits == 32 {
							if a != row[j] {
								t.Fatal("wrong FP32 row")
							}
							want += float32(a * x[j])
						} else {
							q := 0
							if peak > 0 {
								q = int(math.RoundToEven(float64(a / (peak / div))))
							}
							if float32(q)*(peak/div) != row[j] {
								t.Fatalf("wrong row %d %d", i, j)
							}
							act := int(math.RoundToEven(float64(x[j] * (127 / xmax))))
							d += q * act
						}
					}
					if bits != 32 {
						want += float32(float32(float32(d)*(xmax/127)) * (peak / div))
					}
				}
				if want != v {
					t.Fatalf("k=%d layout=%d row=%d want=%g got=%g", k, layout, i, want, v)
				}
			}
			if k == 96 && testing.AllocsPerRun(8, func() { p.MulVec(y, x, scratch); p.Row(row, 3) }) != 0 {
				t.Fatalf("allocation %d", layout)
			}
			if !p.MulVec(y, make([]float32, k), scratch) || !slices.Equal(y, make([]float32, m)) {
				t.Fatal("zero input")
			}
		}
	}
}

func TestProjectionBounds(t *testing.T) {
	w := make([]float32, 2*16)
	for _, layout := range []ProjectionLayout{0, FP32x8, FP32x16, Q8Pair32, Q4Pair32, 255} {
		if _, ok := PackProjection(w, 2, 16, layout); ok {
			t.Fatal("accepted invalid layout", layout)
		}
	}
	for _, x := range []float32{math.SmallestNonzeroFloat32, math.Float32frombits(0x00800000), float32(math.NaN()), float32(math.Inf(-1))} {
		w[0] = x
		if _, ok := PackProjection(w, 2, 16, Q8Pair); ok {
			t.Fatal("accepted weight", x)
		}
		if _, ok := QuantizeActivation(make([]int8, len(w)), w); ok {
			t.Fatal("accepted activation", x)
		}
	}
	clear(w)
	p, ok := PackProjection(w, 2, 16, Q4Row)
	if !ok || p.Row(w[:16], -1) || p.Row(w[:16], 2) || p.Row(w, 1) || p.MulVec(w[:2], w[:16], make([]int8, 15)) {
		t.Fatal("bad shape")
	}
	x := []float32{-127, -5.5, -2.5, -1.5, -.5, 0, .5, 1.5, 2.5, 5.5, 127}
	q := make([]int8, len(x))
	if s, ok := QuantizeActivation(q, x); !ok || s != 1 || !slices.Equal(q, []int8{-127, -6, -2, -2, 0, 0, 0, 2, 2, 6, 127}) {
		t.Fatal("tie rounding", q)
	}
}
