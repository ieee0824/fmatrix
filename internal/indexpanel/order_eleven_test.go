//go:build !armprobe || orderprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestOrderSingles(t *testing.T) {
	// A strict ordering of the high pair IDs is essential for the
	// full-word comparison, including IDs with bit 31 set.
	const x, y uint32 = 5 | 755<<10 | 1542<<21, 702 | 1230<<10 | 510<<21
	count := 0
	for d := uint32(3); d < 128; d++ {
		for c := uint32(2); c < d; c++ {
			for b := uint32(1); b < c; b++ {
				for a := uint32(0); a < b; a++ {
					s := a | b<<8 | c<<16 | d<<24
					u, v, w := orderCode(x, y, s)
					if w >= 1<<24 || orderSingles(u, v, w) != s {
						t.Fatalf("lost high bits %#x %#x %#x %#x", s, u, v, w)
					}
					count++
				}
			}
		}
	}
	if count != 10668000 {
		t.Fatal(count)
	}
}

func TestOrderProduct(t *testing.T) {
	for _, m := range []int{1, 2, 17, 63, 64, 65, 129, 513, 4096} {
		c := quotaColumns(m)
		local, err := PackQuotaLocal(c, m, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		raw := slices.Clone(c)
		p, err := PackOrderEleven(raw, m, 128, 16)
		if err != nil || p.Bytes() != 11*m || p.WorkLen4() != 3150 {
			t.Fatal(err)
		}
		clear(raw)
		var seen [5]bool
		for i := range m {
			r := p.row(i)
			x, y, s := local.words[3*i], local.words[3*i+1], local.words[3*i+2]
			if s != r[2] || r[0]&0x1ffc00 != x&0x1ffc00 || r[1]&0x1ffc00 != y&0x1ffc00 {
				t.Fatal("middle or singles", i)
			}
			for _, mask := range []uint32{1023, 0xffe00000} {
				a, b := x&mask, y&mask
				if a == b || a != r[0]&mask && a != r[1]&mask || b != r[0]&mask && b != r[1]&mask {
					t.Fatal("not a permutation", i)
				}
			}
			z := 0
			for j := range 4 {
				if s>>(8*j)&255 < 64 {
					z++
				}
			}
			seen[z] = true
		}
		if m == 4096 && slices.Contains(seen[:], false) {
			t.Fatal("untested z", seen)
		}
		checkNarrowProduct(t, m, c, p)
		c[len(c)-1] = c[len(c)-2]
		if _, err := PackOrderEleven(c, m, 128, 16); err != ErrShape {
			t.Fatal("accepted duplicate")
		}
	}
}
