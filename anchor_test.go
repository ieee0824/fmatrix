package fmatrix

import (
	"math"
	"testing"
)

func TestLeadingZerosWithSignedScales(t *testing.T) {
	const m, k, n = 64, 32, 9
	for _, start := range []int{1, 11, 17, 31} {
		a := make([]float32, m*k)
		b := make([]float32, k*n)
		for i := range m {
			factor := []float32{1, -1, .5, -.5, 2, -2, 4, -4}[i%8]
			for j := range k {
				// A negative scale also changes the sign bit of leading zeroes.
				v := float32(0)
				if j >= start {
					v = float32(j + 1)
				}
				a[i*k+j] = v * factor
			}
		}
		for i := range b {
			b[i] = float32(i%7 - 3)
		}
		d := Compress(a, m, k, k)
		if d.Rows() != 1 {
			t.Errorf("start=%d: %d representatives, want 1", start, d.Rows())
			continue
		}
		p, ok := d.PackRow16()
		if !ok {
			t.Fatal("Row16")
		}
		restored := make([]float32, len(a))
		p.Unpack(restored)
		for i, x := range a {
			if math.Float32bits(x) != math.Float32bits(restored[i]) {
				t.Fatalf("start=%d: lost bits at %d", start, i)
			}
		}
		got, want := make([]float32, m*n), make([]float32, m*n)
		var w DictionaryWorkspace
		w.MulRow16(got, p, b, n)
		Mul(want, a, b, m, k, n)
		for i, x := range want {
			if x != got[i] {
				t.Fatalf("start=%d: wrong result at %d", start, i)
			}
		}
	}
}
