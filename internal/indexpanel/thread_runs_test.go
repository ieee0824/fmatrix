package indexpanel

import (
	"bytes"
	"slices"
	"testing"

	"fmatrix/internal/arbor"
)

// Inspect the two streams without using the encoder's step decisions.
func runCost(t *testing.T, p *Ribbon) (int, int) {
	t.Helper()
	lo, hi := p.start, len(p.data)
	cost, rows := 0, 0
	for lo < hi {
		hi--
		if p.data[hi] == ribStop {
			if rows != p.m || !bytes.Equal(p.data[lo:hi], make([]byte, hi-lo)) {
				t.Fatal("nonempty stop padding")
			}
			return cost + 6, hi - lo + 1
		}
		k, n, w := ribDecode(p.data[hi])
		if k == ribCopy {
			hi--
			n = int(p.data[hi])
			if n < 2 {
				t.Fatal("bad repeat")
			}
			cost += 14 + ribUnits(w) + 3*n
			rows += n
			n = 1
		} else {
			rows += n
			if k == ribNormal {
				cost += normalCost(w)
			} else {
				c, z := ribGroup(n, w, true)
				if k != z {
					t.Fatal("wrong group kind")
				}
				cost += c
			}
		}
		if k == ribAcross {
			lo += n * w
		} else {
			lo += n * (w &^ 3)
			hi -= n * (w & 3)
		}
	}
	if lo != hi || rows != p.m {
		t.Fatal("bounds", lo, hi, rows, p.m)
	}
	return cost, 0
}

func TestThreadRunBounds(t *testing.T) {
	var recipe arbor.Recipe
	var b [512]int8
	for i := range b {
		b[i] = int8(i*71 - 128)
	}
	verify := func(w int, lens []int) {
		t.Helper()
		var a []int8
		for i, n := range lens {
			var row [128]int8
			for j := range w {
				row[(i&1)*8+j] = 1
			}
			for range n {
				a = append(a, row[:]...)
			}
		}
		m := len(a) / 128
		hint := m * w
		opt, err := PackRibbon(a, m, 128, RibbonCross, &recipe, hint)
		if err != nil {
			t.Fatal(err)
		}
		base, _ := runCost(t, opt)
		want := make([]int32, 4*m)
		var work [512]uint32
		if err = opt.Mul4(want, b[:], work[:]); err != nil {
			t.Fatal(err)
		}
		dst := make([]int32, 4*m+2)
		dst[0], dst[len(dst)-1] = 151, 942
		last := 0
		for mode := threadBridge; mode <= threadPair; mode++ {
			p, err := packThreadMode(a, m, 128, &recipe, hint, mode)
			if err != nil {
				t.Fatal(err)
			}
			cost, gap := runCost(t, p)
			if p.BackingBytes() != p.start+threadReserve(m, hint, 0) {
				t.Fatal("capacity")
			}
			switch mode {
			case threadBridge:
				last = cost
				if cost*5 > 14*base {
					t.Fatal("greedy")
				}
			case threadGap:
				if gap == 0 && cost != last || gap > 0 && cost != last+6 {
					t.Fatal("gap", cost, gap, last)
				}
			case threadProtect:
				if cost*49 > 61*base {
					t.Fatal("protect")
				}
			case threadPair:
				if cost*49 > 55*base {
					t.Fatal("pair")
				}
			}
			for j := range want {
				dst[j+1] = 1234567
			}
			if err = p.Mul4(dst[1:len(dst)-1], b[:], work[:]); err != nil || !slices.Equal(want, dst[1:len(dst)-1]) ||
				dst[0] != 151 || dst[len(dst)-1] != 942 {
				t.Fatal("value", mode, w, lens, err)
			}
		}
	}
	for w := 0; w <= 8; w++ {
		for _, pattern := range [][]int{{1, 1, 2}, {1, 2, 1}, {1, 2, 2, 1, 2}, {1, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4}, {1, 256},
			{1, 1, 1, 256}, {1, 255, 3, 1, 257, 1}, {30, 1, 2, 509, 1, 2, 3}, {1, 254, 256, 511, 769, 2}} {
			verify(w, pattern)
		}
	}
}

func TestThreadRunFallback(t *testing.T) {
	var r arbor.Recipe
	a := make([]int8, 128*97)
	for i := range 128 {
		a[128*63+i] = 1
	}
	a[128*55+17] = 1
	for mode := threadGap; mode <= threadPair; mode++ {
		for _, hint := range []int{-1, 0, 129, 128 * 97, 128*97 + 1} {
			p, e := packThreadMode(a, 97, 128, &r, hint, mode)
			q, _ := PackSprout(a, 97, 128, SproutSized, &r, 129)
			if e != nil || p.signed || !bytes.Equal(p.data, q.data) {
				t.Fatal(mode, hint, e)
			}
			a[len(a)-1] = -1
			if p, e = packThreadMode(a, 97, 128, &r, hint, mode); p != nil || e != ErrShape {
				t.Fatal("accepted invalid suffix")
			}
			a[len(a)-1] = 0
		}
	}
	// Two words lost at a repair boundary may leave a gap. Also force
	// too small, exact and excessive reservations without unsigned fallback.
	clear(a)
	for i := 0; i < 97; i++ {
		w := i % 11
		if i >= 30 && i <= 32 {
			w = 2
		}
		for j := range w {
			a[128*i+j+i%7] = 1
		}
	}
	for mode := threadGap; mode <= threadPair; mode++ {
		old, err := packThreadMode(a, 97, 128, &r, -1, mode)
		if err != nil {
			t.Fatal(err)
		}
		for _, hint := range []int{0, 35, 97 * 128} {
			p, e := packThreadMode(a, 97, 128, &r, hint, mode)
			if e != nil || !p.signed {
				t.Fatal(e)
			}
			x, gap := runCost(t, p)
			y, other := runCost(t, old)
			if gap != 0 {
				x -= 6
			}
			if other != 0 {
				y -= 6
			}
			if x != y || p.BackingBytes() > old.BackingBytes() {
				t.Fatal("bad retry")
			}
		}
	}
}
