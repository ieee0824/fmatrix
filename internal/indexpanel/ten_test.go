//go:build !armprobe || tenprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestTenDigits(t *testing.T) {
	var p Ten
	first := p.dictionary()
	seen := make([]bool, 1<<19)
	count := 0
	for a := uint32(0); a <= 11; a++ {
		for b := a; b <= 11; b++ {
			for c := b; c <= 11; c++ {
				for d := c; d <= 24; d++ {
					for e := d; e <= 24; e++ {
						for f := e; f <= 24; f++ {
							ids := [6]uint32{a << 6, b<<6 | 1, c<<6 | 2, d<<6 | 3, e<<6 | 4, f<<6 | 5}
							r := p.pairCode(&first, ids)
							if r >= 508<<10 || seen[r] {
								t.Fatal("collision", r)
							}
							seen[r] = true
							x, y, z := p.digits(r)
							if x != a|b<<4|c<<8 || y != d || z != e|f<<5 {
								t.Fatal("inverse", ids, r, x, y, z)
							}
							count++
						}
					}
				}
			}
		}
	}
	if count != 358995 {
		t.Fatal(count)
	}
}

func TestTenProduct(t *testing.T) {
	for _, m := range []int{1, 2, 17, 63, 64, 65, 129, 513, 4096} {
		cols := quotaColumns(m)
		local, err := PackQuotaLocal(cols, m, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		raw := slices.Clone(cols)
		p, err := PackTen(raw, m, 128, 16)
		if err != nil || p.Bytes() != 10*m+3722 || p.WorkLen4() != 3150 {
			t.Fatal(err)
		}
		clear(raw)
		ids := func(a, b uint32) [6]uint32 {
			return [6]uint32{a & 1023, b & 1023, a >> 10 & 2047, a >> 21, b >> 10 & 2047, b >> 21}
		}
		for i := range m {
			r := p.row(i)
			expected := ids(local.words[i*3], local.words[i*3+1])
			slices.Sort(expected[:])
			if r[2] != local.words[i*3+2] || ids(r[0], r[1]) != expected {
				t.Fatal("not the same operands", i)
			}
		}
		checkNarrowProduct(t, m, cols, p)
		cols[0] = 128
		if _, err := PackTen(cols, m, 128, 16); err != ErrShape {
			t.Fatal("invalid first position")
		}
	}
}
