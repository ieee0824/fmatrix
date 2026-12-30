package tritcarry

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRepair28Masks(t *testing.T) {
	var buf [16 + 128]int8
	for off := range 16 {
		z := buf[off : off+128]
		for pos := range z {
			for x := range 256 {
				z[pos] = int8(x)
				var want [2]uint64
				if low28Exception[x] {
					want[pos/64] = 1 << uint(pos%64)
				}
				mask := [2]uint64{^uint64(0), ^uint64(0)}
				repair28Masks(z, mask[:])
				if mask != want {
					t.Fatal(off, pos, x, mask, want)
				}
			}
			z[pos] = 0
		}
	}
	rng := rand.New(rand.NewPCG(51, 28))
	for n := 1; n <= 129; n++ {
		z := make([]int8, 64*n)
		dst := make([]uint64, n)
		want := make([]uint64, n)
		for i := range z {
			z[i] = int8(rng.Uint32())
			if low28Exception[byte(z[i])] {
				want[i/64] |= 1 << uint(i%64)
			}
		}
		repair28Masks(z, dst)
		if !slices.Equal(want, dst) {
			t.Fatal(n)
		}
	}
}

func TestScanRepair28Budget(t *testing.T) {
	for _, m := range []int{1, 9, 10, 18, 19, 20, 41, 319, 320, 330, 8192, 8193} {
		for _, overlap := range []bool{false, true} {
			p, err := PackColumns(make([]int8, m*128), m, 128, Lookup28, overlap)
			if err != nil {
				t.Fatal(m, err)
			}
			z := p.core.data
			for _, count := range []int{0, 1, 63, 64, 65, 127, 128, 129, 130, 191, 192, 193, 255, 256, 257, 1025, len(z)} {
				if count > len(z) {
					continue
				}
				clear(z)
				for j := 0; j < count; j++ {
					z[(j*259+len(z)-1)%len(z)] = []int8{33, -64, 99, 117}[j%4]
				}
				for _, cap := range []int{-1, 0, max(0, count*4-1), count * 4, len(z) * 4} {
					old, e1 := p.CheckRepair28(cap)
					cur, e2 := p.ScanRepair28(cap)
					if e1 != e2 || old.lookup.core != cur.lookup.core || old.fallback != cur.fallback || !slices.Equal(old.events, cur.events) ||
						(e1 == nil && (old.Bytes() != cur.Bytes() || old.BackingBytes() != cur.BackingBytes())) {
						t.Fatal(m, count, cap, e1, e2, len(old.events), len(cur.events))
					}
				}
			}
		}
	}
}

func TestScanRepair28Resume(t *testing.T) {
	p, err := PackColumns(make([]int8, 40*8192), 40, 8192, Lookup28, false)
	if err != nil {
		t.Fatal(err)
	}
	z := p.core.data
	for _, start := range []int{128, 129, 191, 192, 8191, 8192, 8193, 16383, 16384, 16385, len(z) - 1} {
		clear(z)
		for i := range 128 {
			z[i] = -64
		}
		z[start] = 117
		z[len(z)-1] = -92
		a, _ := p.CheckRepair28(520)
		b, err := p.ScanRepair28(520)
		if err != nil || a.fallback || b.fallback || !slices.Equal(a.events, b.events) {
			t.Fatal(start, err, len(a.events), len(b.events))
		}
	}
	for _, p := range []*WidePlan{nil, {}, {core: &Plan{}, code: Shift28}} {
		if _, err := p.ScanRepair28(0); err != ErrShape {
			t.Fatal(err)
		}
	}
}
