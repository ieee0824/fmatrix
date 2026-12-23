package main

import (
	"bytes"
	"slices"
	"testing"

	"fmatrix/internal/intproduct"
)

func TestIslandCounts(t *testing.T) {
	for q := 2; q <= 15; q++ {
		for d := 1; d < q; d++ {
			for _, aligned := range []bool{false, true} {
				x := islands(q, d, aligned, false)
				m := encode(new(bytes.Buffer), x)
				y := islands(q, d, aligned, true)
				want, got := make([]int64, q*q), make([]int64, q*q)
				intproduct.Triple(want, y.x, y.y, q, y.k, q)
				x.closed(got)
				if !slices.Equal(got, want) {
					t.Fatal("island formula", q, d, aligned)
				}
				z := 1 + 2*(q-1)*(d+1)
				p, r := z+q-1, 3*q-2
				if aligned {
					p += d * (q - 1) * (q - 1)
					r += d * (q - 1) * (q - 1)
				}
				if m.P != uint64(p) || m.Rank != uint64(r) || m.ZA != z || m.ZB != z ||
					m.S != uint64(2*(q-1)*(q-1)*(d+1)+2*q-1) {
					t.Fatal("island counts", q, d, aligned, m, p, r)
				}
			}
		}
	}
}
