package fmatrix

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPanel4Boundaries(t *testing.T) {
	r := rand.New(rand.NewPCG(487, 237))
	for _, k := range []int{1, 2, 3, 4, 6, 7, 8, 9, 14, 16, 24, 31, 32, 33, 61, 63, 64, 65, 66, 71, 77, 79, 127, 129, 193, 255, 256, 511, 512} {
		m, n := 1+r.IntN(35), 65+r.IntN(32)
		if k == 65 || k == 512 {
			n = 273
		}
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := range a {
			a[i] = float32(r.NormFloat64())
		}
		for i := range b {
			if i/n%4 == 0 {
				b[i] = float32(r.IntN(3) - 1)
			} else {
				b[i] = r.Float32()*2 - 1
			}
		}
		for _, compact := range []bool{true, false} {
			header := 0
			if compact {
				header = 4
			}
			p, ok := PackPiPanel4Left(slices.Clone(a), m, k, compact)
			if !ok {
				t.Fatal(m, k)
			}
			step, lens, ok := p.RightPanelBytes(b, n)
			if !ok || step < 4 || step > 32 || 256%step != 0 {
				t.Fatal(k, n, step)
			}
			// Each possible start. Check one short, one random and one
			// complete suffix, including the partial last unit.
			for i := range lens {
				z := len(lens)
				for _, j := range []int{i + 1, i + 1 + r.IntN(z-i), z} {
					start, end := step*i, min(step*j, n)
					w := end - start
					x := make([]float32, k*w)
					for row := range k {
						copy(x[row*w:], b[row*n+start:row*n+end])
					}
					prefix := []byte{9, 8, 7}
					wire, ok := p.AppendPi(prefix, x, w)
					orig, left, valid := AppendPiPanel4(prefix, a, x, m, k, w, compact)
					if !ok || !valid || !bytes.Equal(wire, orig) || left+header != p.Bytes() {
						t.Fatal(k, n, i, j, "wire")
					}
					size := p.Bytes() + len(prefix)
					for _, c := range lens[i:j] {
						size += c
					}
					if size != len(wire) {
						t.Fatal(k, n, i, j, "length", size, len(wire))
					}
				}
			}
			if _, _, ok := p.RightPanelBytes(b[:len(b)-1], n); ok {
				t.Fatal("truncated B")
			}
			if _, ok := p.AppendPi(nil, b, n+1); ok {
				t.Fatal("wrong n")
			}
		}
	}
	if _, ok := PackPiPanel4Left(nil, 0, 1, true); ok {
		t.Fatal("zero size")
	}
}
