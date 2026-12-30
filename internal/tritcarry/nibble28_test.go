package tritcarry

import (
	"math/bits"
	"testing"
)

// In a high/low-nibble AND classifier, each bit covers one Cartesian
// product. A conflicting cross entry forces two exceptions into different
// bits, even if the 13 non-code bytes can be classified arbitrarily.
func scan28Witness(t *testing.T, a, b, goal int) {
	t.Helper()
	var good [256]bool
	var bad []int
	for _, w := range low28Words() {
		x := byte(low28Byte(w))
		y := (a*int(x) + b) & 255
		if low28Exception[x] {
			bad = append(bad, y)
		} else {
			good[y] = true
		}
	}
	if len(bad) != 37 {
		t.Fatal("alphabet")
	}
	var conflict [37]uint64
	for i, x := range bad {
		for j, y := range bad {
			if good[x&240|y&15] || good[y&240|x&15] {
				conflict[i] |= 1 << uint(j)
			}
		}
	}
	var find func(uint64, int) bool
	find = func(candidates uint64, left int) bool {
		if left == 0 {
			return true
		}
		for bits.OnesCount64(candidates) >= left {
			i := bits.TrailingZeros64(candidates)
			candidates &= candidates - 1
			if find(candidates&conflict[i], left-1) {
				return true
			}
		}
		return false
	}
	if !find((1<<37)-1, goal) {
		t.Fatal("missing lower bound", a, b, goal)
	}
}

func TestScan28RectangleLimit(t *testing.T) {
	scan28Witness(t, 1, 0, 11)
	// Adding 16 rotates the high nibble. Replacing y with 15-y
	// separately permutes the high and low nibbles. Consequently 64
	// positive odd slopes and 16 translations represent all 32768 maps.
	for a := 1; a <= 127; a += 2 {
		for b := range 16 {
			scan28Witness(t, a, b, 7)
		}
	}
	// For the original code these eleven rectangles attain the bound.
	unscaled := [...][2]uint16{
		{0x0404, 0x0082}, {0x0608, 0x0010}, {0x0a48, 0x2000}, {0x1250, 0x0008},
		{0x2020, 0x8200}, {0x0080, 0xc960}, {0x0100, 0x0d27}, {0x0410, 0x00c0},
		{0x0820, 0x0601}, {0x1060, 0x1000}, {0x1000, 0x1009},
	}
	for _, w := range low28Words() {
		x := byte(low28Byte(w))
		hit := false
		for _, r := range unscaled {
			if (r[0]>>(x>>4))&(r[1]>>(x&15))&1 != 0 {
				hit = true
			}
		}
		y := x * 9
		found := nibble28Table[y>>4]&nibble28Table[16+(y&15)] != 0
		if hit != low28Exception[x] || found != hit {
			t.Fatal(w, x, y)
		}
	}
	for _, m := range nibble28Table {
		if m >= 128 {
			t.Fatal(m)
		}
	}
}

func TestNibble28Lanes(t *testing.T) {
	words := low28Words()
	for off := range 16 {
		var buf [16 + 128]int8
		z := buf[off : off+128]
		for p := range z {
			for _, w := range words {
				x := low28Byte(w)
				z[p] = x
				if nibble28OK(z) == low28Exception[byte(x)] {
					t.Fatal(off, p, x)
				}
			}
			z[p] = 0
		}
	}
}
