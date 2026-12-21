package fmatrix

import (
	"encoding/hex"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPairWire(t *testing.T) {
	// Two shared rows, the first row in the high bit, odd depth.
	a := []float32{0, 2, 3, 4, 5, 0}
	b := []float32{0, 4, 2, 5, 3, 0}
	p, ok := PackPairedBytes(a, b, 2, 3, 2, true)
	if !ok || p.Shared() != 1 || p.Bytes() != 18 || p.LeftBytes() != p.Bytes() {
		t.Fatal(ok, p)
	}
	if got := hex.EncodeToString(p.AppendTo(nil)); got != "01000000000000c000000080000204050300" {
		t.Fatal(got)
	}
}

func TestPairOverlaps(t *testing.T) {
	rng := rand.New(rand.NewPCG(801, 44))
	for iter := range 120 {
		m, n, k := 1+rng.IntN(137), 1+rng.IntN(139), 1+rng.IntN(19)
		if iter%3 == 1 {
			m, n = 129, 120
		}
		a, b := make([]float32, m*k), make([]float32, n*k)
		for _, v := range [][]float32{a, b} {
			for i := range v {
				if rng.IntN(100) < iter%101 {
					v[i] = float32(rng.IntN(255) + 1)
				}
			}
		}
		rows := min(m, n, rng.IntN(6)*32)
		if rows < min(m, n) {
			// One mismatch suffices, even if every later entry matches again.
			a[rows*k], b[rows] = 1, 2
		}
		for i := range min(m, n) {
			if i == rows {
				continue
			}
			for l := range k {
				b[l*n+i] = a[i*k+l]
			}
		}
		p, ok := PackPairedBytes(a, b, m, k, n, true)
		if !ok {
			t.Fatal(iter)
		}
		want := rows / 32
		if m == n && rows == m {
			want = (m + 31) / 32
		}
		if p.Shared() != want {
			t.Fatal(iter, m, k, n, rows, p.Shared(), want)
		}
		x, y := make([]float32, len(a)), make([]float32, len(b))
		p.Unpack(x, y)
		if !slices.Equal(a, x) || !slices.Equal(b, y) {
			t.Fatal(iter, "unpack")
		}
		c := make([]float32, m*n)
		var full, mirrored, scalar uint64
		for i := range m {
			for j := range n {
				for z := 0; z < k; z += 2 {
					if a[i*k+z] != 0 && b[z*n+j] != 0 {
						scalar++
					}
					if z+1 < k && a[i*k+z+1] != 0 && b[(z+1)*n+j] != 0 {
						scalar++
					}
					x := a[i*k+z] != 0 || z+1 < k && a[i*k+z+1] != 0
					y := b[z*n+j] != 0 || z+1 < k && b[(z+1)*n+j] != 0
					if x && y {
						full++
						if i/32 <= j/32 || i/32 >= want {
							mirrored++
						}
					}
				}
			}
		}
		if u, v := p.Updates(); u != mirrored || v != full {
			t.Fatal("update counts", iter, u, v, mirrored, full)
		}
		for _, mul := range []func([]float32){p.Mul, p.MulFull} {
			for i := range c {
				c[i] = -1
			}
			mul(c)
			for i := range m {
				for j := range n {
					var result uint32
					for z := range k {
						result += uint32(a[i*k+z]) * uint32(b[z*n+j])
					}
					if c[i*n+j] != float32(result) {
						t.Fatal(iter, i, j, c[i*n+j], result)
					}
				}
			}
		}
		work, ok := EstimateByteWork(a, b, m, k, n, true)
		if !ok || work.Dense != uint64(m*k*n) || work.CSR != scalar || work.Paired != mirrored {
			t.Fatal("estimate", iter, work, scalar, mirrored)
		}
	}
}
