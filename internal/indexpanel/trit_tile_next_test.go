package indexpanel

import (
	"bytes"
	"testing"
)

func TestTritPreferTile(t *testing.T) {
	for _, x := range []struct {
		m, d, s int
		dual    bool
		terms   int
		lo, hi  int
	}{
		{1, 0, 128, false, 0, -1807, -1807},
		{15, 1, 128, true, 128, -2255, -1768},
		{16, 1, 128, true, 128, 11383, 11493},
		{17, 1, 128, true, 128, 8214, 9478},
		{31, 1, 128, true, 1395, -24255, -11487},
		{32, 1, 128, true, 1440, -69, 151},
		{16, 1, 128, true, 730, -55, 55},
		{16, 1, 128, false, 1264, -3899, 12643},
		{31, 61, 128, false, 3968, 657, 53801},
		{31, 90, 128, true, 3968, 676, 17236},
		{509, 0, 128, true, 21744, -23920, -8944},
		{4093, 0, 128, true, 174587, -11494, 3482},
		{4096, 4096, 512, false, 524288, 487022124, 558849580},
		{4096, 4096, 256, true, 524288, 475950638, 540962350},
	} {
		lo, hi := tritTileBounds(x.m, x.d, x.s, x.dual, x.terms)
		pick := TritPreferTile(x.m, x.d, x.s, x.dual, x.terms)
		if lo != x.lo || hi != x.hi || pick != (x.lo+x.hi > 0) {
			t.Fatalf("%+v got [%d,%d] tile=%t", x, lo, hi, pick)
		}
	}
}

func TestTritPreferTileRange(t *testing.T) {
	for _, x := range [][5]int{
		{0, 1, 128, 0, 0}, {4097, 1, 128, 0, 0}, {128, -1, 128, 0, 0},
		{128, 4097, 128, 0, 0}, {128, 1, 127, 0, 0}, {128, 1, 513, 0, 0},
		{128, 1, 257, 1, 0}, {128, 1, 128, 0, -1}, {128, 1, 128, 0, 16385},
	} {
		if TritPreferTile(x[0], x[1], x[2], x[3] != 0, x[4]) {
			t.Fatalf("invalid metadata selected tile: %v", x)
		}
	}
}

// Check the high-density endpoints of the sufficient conditions, including
// every possible remainder. The analytical proof covers interior values.
func TestTritPreferTileSufficient(t *testing.T) {
	for m := 16; m <= 4096; m++ {
		for _, dual := range []bool{false, true} {
			d := 61
			if dual {
				d = 90
			}
			if lo, _ := tritTileBounds(m, d, 128, dual, 128*m); lo <= 0 {
				t.Fatalf("dense m=%d d=%d dual=%t lower=%d", m, d, dual, lo)
			}
			if m < 128 {
				continue
			}
			for _, d := range [...]int{0, 1, 12, 99, 4096} {
				terms := m * min(128, 29+d)
				if lo, _ := tritTileBounds(m, d, 128, dual, terms); lo <= 0 {
					t.Fatalf("shortcut m=%d d=%d dual=%t lower=%d", m, d, dual, lo)
				}
			}
		}
	}
}

// This small family fills the gap between zero and thirteen updates in
// the development set. The same logical x+y -> x updates are valid for
// both signs. Changing all signs can change the better setup strategy.
func TestTritPreferTileSmallPrograms(t *testing.T) {
	for d := 1; d <= 12; d++ {
		cmd := make([]uint32, d)
		for j := range cmd {
			x, y := uint32(2*j), uint32(2*j+1)
			cmd[j] = x | y<<9 | x<<23
		}
		for _, m := range []int{1, 15, 16, 17, 31, 32} {
			for _, sign := range []int8{-1, 1} {
				for _, width := range []int{2 * d, 46, 80, 128} {
					a := make([]int8, 128*m)
					for i := range m {
						for j := range width {
							a[128*i+j] = sign
						}
					}
					terms := m * (width - d)
					for b := range 2 {
						dual := b != 0
						got := make([]byte, (2-b)*m+2*terms)
						want := make([]byte, len(got))
						if !tritBookBasis(want, a, m, 128, dual, cmd) ||
							!tritBookTile(got, a, m, 128, dual, cmd) || !bytes.Equal(got, want) {
							t.Fatalf("m=%d d=%d sign=%d width=%d dual=%t", m, d, sign, width, dual)
						}
					}
				}
			}
		}
	}
}
